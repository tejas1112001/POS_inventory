import { FormSheet } from '@/components/kit/Form';
import { useConfirm } from '@/components/feedback/ConfirmDialog';
import { api } from '@/services/api';
import { toast } from '../../../shared/toast/store';

// QuickAddDialog: "+ Add New" on a form. It adds a record (category,
// sub-category, brand, unit, customer, supplier) with the same fields and
// checks as its own page (a RecordsPage config from pages/recordConfigs),
// then hands the saved record to onCreated so the form can select it. The
// user stays on the form and keeps what they typed.
//
// Render it outside the page's own <form>: React passes events from a
// dialog (a portal) up to its parents, so a submit inside it would also
// submit that form.
export default function QuickAddDialog({ config, open, onOpenChange, onCreated, initial }) {
  const noun = config.noun.toLowerCase();
  const confirm = useConfirm();
  const save = async (values) => {
    if (config.beforeSave && !(await config.beforeSave(values, {}, confirm))) {
      throw new Error('Not saved. Change the details and save again.');
    }
    const created = await api.post(config.endpoint, config.payload(values, {}), { quiet: true });
    toast.success(`${config.noun} "${created?.name ?? values.name}" added and selected.`);
    onCreated(created);
  };
  return (
    <FormSheet
      open={open}
      onOpenChange={onOpenChange}
      title={`Add ${noun}`}
      description={`The new ${noun} is selected on the form when you save. Nothing you typed there is lost.`}
      defaultValues={{ ...config.defaults({}), ...(initial || {}) }}
      onSubmit={save}
      submitLabel={`Add ${noun}`}
    >
      {config.fields({})}
    </FormSheet>
  );
}
