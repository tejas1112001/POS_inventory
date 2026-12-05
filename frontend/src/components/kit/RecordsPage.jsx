import { useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { Eye, Pencil, Plus, Trash2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { usePermission } from '@/context/PermissionContext';
import { useConfirm } from '@/components/feedback/ConfirmDialog';
import { api } from '@/services/api';
import { toast } from '../../../shared/toast/store';
import usePagedList from '@/hooks/usePagedList';
import DataTable from './DataTable';
import FilterBar from './FilterBar';
import RowActions from './RowActions';
import { EmptyState } from './States';
import { FormSheet, STATUS_OPTIONS } from './Form';
import RecordView from './RecordView';
import InUseDialog from './InUseDialog';

// RecordsPage: a server-paged list with search, a status filter, add/edit
// in a sheet and delete with confirmation. Used by categories, brands,
// units, customers and suppliers.
//   config: { endpoint, module, noun, nounPlural, searchHint,
//             columns, fields(row), defaults(row), payload(values, row),
//             extraActions(row, navigate) — more row actions, optional,
//             view(row) — rows of a read-only View sheet, optional,
//             countsProducts — a record used by products cannot be deleted,
//             productsLink(row), canMove — see InUseDialog }
export default function RecordsPage({ config, startNew = false }) {
  const { endpoint, module, noun, nounPlural, searchHint, columns, fields, defaults, payload } = config;
  const { hasPermission } = usePermission();
  const confirm = useConfirm();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const list = usePagedList(endpoint, { filters: ['status'] });
  const [editing, setEditing] = useState(startNew ? {} : null); // null: closed, {}: new, row: edit
  const [viewing, setViewing] = useState(null); // the row shown read-only
  const [inUse, setInUse] = useState(null); // a row whose delete was refused (products use it)
  const can = (a) => hasPermission(module, a);

  // /add-… addresses open the "new" sheet on the list.
  useEffect(() => {
    if (startNew) setEditing({});
  }, [startNew]);

  const close = (open) => {
    if (open) return;
    setEditing(null);
    if (startNew) navigate(pathname.replace(/^\/add-(.*)$/, (_, n) => `/${n.endsWith('y') ? `${n.slice(0, -1)}ies` : `${n}s`}`), { replace: true });
  };

  const save = async (values) => {
    const isNew = !editing?.id;
    if (config.beforeSave && !(await config.beforeSave(values, editing, confirm))) {
      throw new Error('Not saved. Change the details and save again.');
    }
    const body = payload(values, editing);
    if (isNew) await api.post(endpoint, body, { quiet: true });
    else await api.put(`${endpoint}/${editing.id}`, body, { quiet: true });
    toast.success(isNew ? `${noun} added.` : `${noun} updated.`);
    list.reload();
  };

  const remove = async (row) => {
    // A record that products use cannot be deleted (the server refuses it).
    if (config.countsProducts && Number(row.productCount) > 0) {
      setInUse(row);
      return;
    }
    const ok = await confirm({
      title: `Delete ${noun.toLowerCase()} "${row.name}"?`,
      body: 'It is hidden from lists and forms. Past documents keep its name.',
      confirmLabel: 'Delete',
      destructive: true,
    });
    if (!ok) return;
    try {
      await api.delete(`${endpoint}/${row.id}`, { quiet: true });
      toast.success(`${noun} deleted.`);
      list.reload();
    } catch (err) {
      if (err?.code === 'IN_USE') {
        setInUse({ ...row, productCount: err.details?.productCount ?? row.productCount });
        list.reload();
        return;
      }
      toast.error(err.message || `The ${noun.toLowerCase()} could not be deleted.`);
    }
  };

  const filtered = list.search || list.values.status;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <FilterBar
        actions={
          can('create') && (
            <Button type="button" className="max-sm:h-11" onClick={() => setEditing({})}>
              <Plus className="size-4" aria-hidden="true" /> Add {noun.toLowerCase()}
            </Button>
          )
        }
        search={list.search}
        onSearch={list.setSearch}
        placeholder={searchHint || `Search ${nounPlural.toLowerCase()}…`}
        filters={[{ key: 'status', label: 'Status', allLabel: 'All statuses', options: STATUS_OPTIONS }]}
        values={list.values}
        onFilter={list.setFilter}
        onClear={list.clearFilters}
      />
      <DataTable
        label={nounPlural}
        columns={columns}
        rows={list.rows}
        loading={list.loading}
        error={list.error}
        onRetry={list.reload}
        total={list.total}
        page={list.page}
        size={list.size}
        pageSizes={list.pageSizes}
        onPage={list.setPage}
        onSize={list.setSize}
        empty={
          filtered ? (
            <EmptyState title={`No ${nounPlural.toLowerCase()} match`} action={<Button variant="outline" onClick={list.clearFilters}>Clear filters</Button>}>
              Try another search or status.
            </EmptyState>
          ) : (
            <EmptyState
              title={`No ${nounPlural.toLowerCase()} yet`}
              action={can('create') && <Button onClick={() => setEditing({})}>Add {noun.toLowerCase()}</Button>}
            />
          )
        }
        actions={(row) => (
          <RowActions
            label={row.name}
            actions={[
              ...(config.extraActions ? config.extraActions(row, navigate) : []),
              config.view && { label: 'View', icon: Eye, onSelect: () => setViewing(row) },
              can('edit') && { label: 'Edit', icon: Pencil, onSelect: () => setEditing(row) },
              can('delete') && { label: 'Delete', icon: Trash2, destructive: true, onSelect: () => remove(row) },
            ]}
          />
        )}
      />
      <FormSheet
        open={!!editing}
        onOpenChange={close}
        title={editing?.id ? `Edit ${noun.toLowerCase()}` : `Add ${noun.toLowerCase()}`}
        defaultValues={defaults(editing || {})}
        onSubmit={save}
        submitLabel={editing?.id ? 'Save changes' : `Add ${noun.toLowerCase()}`}
      >
        {fields(editing || {})}
      </FormSheet>
      {config.view && (
        <RecordView
          config={config}
          row={viewing}
          onOpenChange={(o) => !o && setViewing(null)}
          onEdit={
            can('edit')
              ? (r) => {
                  setViewing(null);
                  setEditing(r);
                }
              : undefined
          }
        />
      )}
      {config.countsProducts && <InUseDialog config={config} row={inUse} onOpenChange={(o) => !o && setInUse(null)} onDone={list.reload} />}
    </div>
  );
}
