import React, { useEffect, useMemo, useState } from 'react';
import { ExternalLink } from 'lucide-react';
import { Link } from 'react-router-dom';
import { api } from '../../services/api';
import { loadLists } from '../../services/lists';
import { useShopSettings } from '../../hooks/useShopSettings';
import { formatCurrency, todayInShop } from '../../lib/format';
import { dateProblems } from '../../lib/productDates';
import { mrpBody, mrpPackBody, mrpWarning } from '../../lib/mrp';
import EntityForm from './EntityForm';
import ProductUnitsEditor from './ProductUnitsEditor';
import { forgetUploads, fromServer, picturesOf, sameList } from '../../lib/productImages';
import { uploadProductPictures } from '../../services/productImages';
import ProductImagesField from '../products/ProductImagesField';
import { unitRowsFromProduct, unitsPayload, unitsProblem } from '../../lib/productUnits';
import { fmtQty } from '../../lib/qty';
import { alertOnlyInventories, attrColumns, rowsFromProduct, rowsProblems, variantsPayload } from '../../lib/variantRows';
import { usePermission } from '../../context/PermissionContext';
import { useConfirm } from '../feedback/ConfirmDialog';
import VariantRowsEditor from '../products/VariantRowsEditor';

// current is the product's own choice: it stays in the list when the list
// does not have it (deleted since, or not this user's to see), so the form
// never shows "Select" for a value it still holds.
const buildSelectOptions = (items = [], current = '', currentName = '') => {
  const known = !current || items.some((item) => String(item.id) === String(current));
  return [
    { label: 'Select', value: '' },
    ...(known ? [] : [{ label: currentName || 'Current choice', value: current }]),
    ...items.map((item) => ({ label: item.name, value: item.id })),
  ];
};

const categoryOf = (sub) => String(sub.category_id ?? sub.categoryId);

// The date rules on an edit (only single products show the dates).
const editDateProblems = (v) =>
  dateProblems({ manufacturedDate: v.manufacturedDate || '', expiryDate: v.expiryDate || '', today: todayInShop(), isNew: false });

// A blank first option, so a product without the value shows "Not set"
// instead of looking like the first choice.
const NOT_SET = { label: 'Not set', value: '' };

const getProductVariants = (product) => {
  return product?.ProductVariants || product?.variants || [];
};

const getInventories = (variant) => {
  const raw = variant?.Inventories || variant?.inventories || [];
  return raw.map((inventory) => ({
    storeId: inventory.storeId || inventory.store || inventory.store_id || '',
    qty: inventory.qty ?? 0,
    quantityAlert: inventory.quantityAlert ?? inventory.quantity_alert ?? 0,
  }));
};

// singleVariantPayload is a single product's one variant. Its stock is
// never sent: only the chosen store's alert when it changed, without qty,
// which the server reads as "keep the stock". Stock changes go through
// Stock Adjustments, so a sale made while the form is open is never undone.
const singleVariantPayload = (product, values, inventories) => {
  const v = getProductVariants(product)[0] || {};
  const saved = inventories.find((inv) => String(inv.storeId) === String(values.storeId));
  return [
    {
      _id: v._id || v.id,
      sku: String(values.sku || '').trim() || v.sku || '',
      itemBarcode: String(values.itemBarcode ?? '').trim(),
      price: values.price === '' ? Number(v.price || 0) : Number(values.price),
      cost: values.cost === '' ? 0 : Number(values.cost),
      weight: Number(v.weight || 0),
      attributes: v.attributes || {},
      manufacturedDate: values.manufacturedDate || null,
      expiryDate: values.expiryDate || null,
      mrp: mrpBody(values.mrp),
      mrpPack: mrpPackBody(values.mrpPack),
      inventories: alertOnlyInventories(values.storeId, values.quantityAlert, saved?.quantityAlert),
    },
  ];
};

// The server names a variant's problem by its place in the request
// (variants[2].sku); these are the matching boxes of the Variants table.
const SERVER_FIELD = { sku: 'sku', itemBarcode: 'itemBarcode', price: 'price', cost: 'cost', mrp: 'mrp', 'inventories[0].qty': 'openingQty', 'inventories[0].quantityAlert': 'alert' };

function serverRowErrors(fields, rows, columns) {
  const live = rows.filter((r) => !r.removed);
  const out = {};
  for (const [k, msg] of Object.entries(fields || {})) {
    const m = /^variants\[(\d+)\]\.(.+)$/.exec(k);
    const row = m && live[Number(m[1])];
    if (!row) continue;
    const f = SERVER_FIELD[m[2]] || (m[2].startsWith('attributes') ? columns[0] : m[2]);
    out[row.key] = { ...(out[row.key] || {}), [f]: msg };
  }
  return out;
}

export default function EditProductForm({ product, onSaved, onCancel }) {
  const [options, setOptions] = useState({
    categories: [],
    brands: [],
    units: [],
    stores: [],
    subCategories: [],
    suppliers: [],
    attributeDefs: [],
  });
  const [isLoading, setIsLoading] = useState(true);
  const { settings } = useShopSettings();
  const pricesIncludeTax = settings?.pricesIncludeTax;
  const confirm = useConfirm();
  const { hasPermission } = usePermission();
  const canAdjust = hasPermission('stock_adjustments', 'create');
  // Variant problems are shown once a save was tried (then as you type).
  const [triedSave, setTriedSave] = useState(false);
  const [serverErrs, setServerErrs] = useState({});
  const hasDims = (product?.variantDims || []).length > 0;

  useEffect(() => {
    let isActive = true;
    const fetchOptions = async () => {
      const [categories, brands, units, stores, subCategories, suppliers, attributeDefs = []] = await loadLists([
        '/api/categories', '/api/brands', '/api/units', '/api/stores', '/api/sub-categories', '/api/suppliers',
        // The names and choices of the product's variant dimensions.
        ...(hasDims ? ['/api/attributes'] : []),
      ]);
      if (!isActive) return;
      setOptions({ categories, brands, units, stores, subCategories, suppliers, attributeDefs });
      setIsLoading(false);
    };

    fetchOptions();
    return () => {
      isActive = false;
    };
  }, [hasDims]);

  // Kept between renders: new objects here would be new starting values,
  // and the form would drop what the user has chosen so far.
  const primaryVariant = useMemo(() => getProductVariants(product)[0] || {}, [product]);
  const inventories = useMemo(() => getInventories(primaryVariant), [primaryVariant]);
  const isSingle = product?.productType === 'single';
  const columns = useMemo(() => attrColumns(product), [product]);
  const defs = useMemo(() => Object.fromEntries((options.attributeDefs || []).map((d) => [d.key, d])), [options.attributeDefs]);
  // The store whose stock and alerts the Variants table shows.
  const variantStore = (v) => v?.storeId || String(options.stores[0]?.id || '');

  const initialValues = useMemo(() => {
    const primaryInventory = inventories[0] || {};
    return {
      name: product?.name || '',
      description: product?.description || '',
      status: product?.status || 'Active',
      categoryId: product?.categoryId || '',
      subCategoryId: product?.subCategoryId || '',
      supplierId: product?.supplierId || '',
      brandId: product?.brandId || '',
      unitId: product?.unitId || '',
      sellingType: product?.sellingType || '',
      slug: product?.slug || '',
      taxType: product?.taxType || '',
      tax: product?.tax ?? '',
      hsnCode: product?.hsnCode || '',
      discountType: product?.discountType || '',
      discountValue: product?.discountValue ?? '',
      barcodeSymbology: product?.barcodeSymbology || '',
      manufacturer: product?.manufacturer || '',
      images: fromServer(picturesOf(product)),
      sku: primaryVariant?.sku || '',
      itemBarcode: primaryVariant?.itemBarcode || '',
      price: primaryVariant?.price ?? '',
      cost: primaryVariant?.cost ?? '',
      mrp: primaryVariant?.mrp ?? '',
      mrpPack: primaryVariant?.mrpPack ?? 1,
      quantityAlert: primaryInventory?.quantityAlert ?? '',
      storeId: primaryInventory?.storeId ? String(primaryInventory.storeId) : '',
      manufacturedDate: primaryVariant?.manufacturedDate || '',
      expiryDate: primaryVariant?.expiryDate || '',
      allowFraction: String(!!product?.allowFraction),
      units: unitRowsFromProduct(product), // H3: other units
      // Variable products: the Variants table and its store.
      variants: { rows: rowsFromProduct(product), storeId: primaryInventory?.storeId ? String(primaryInventory.storeId) : '' },
    };
  }, [product, primaryVariant, inventories]);

  const fields = useMemo(() => {
    const baseFields = [
      {
        // Read-only: the server refuses a change of type.
        name: 'productTypeView',
        label: 'Product type',
        type: 'custom',
        render: () => (
          <p className="flex min-h-10 items-center text-sm">
            {isSingle ? 'Single product' : 'Variable product'}
            <span className="ml-2 text-xs text-gray-500">(cannot be changed)</span>
          </p>
        ),
      },
      {
        name: 'name',
        label: 'Product name',
        required: true,
        placeholder: 'Enter product name',
      },
      {
        name: 'status',
        label: 'Status',
        type: 'select',
        required: true,
        options: ['Active', 'Inactive'],
      },
      {
        name: 'categoryId',
        label: 'Category',
        type: 'select',
        options: buildSelectOptions(options.categories, product?.categoryId, product?.category),
        // A sub-category belongs to one category, so a new category clears it.
        alsoSet: () => ({ subCategoryId: '' }),
      },
      {
        name: 'subCategoryId',
        label: 'Sub-category',
        type: 'select',
        options: (v) => {
          const same = String(v.categoryId) === String(product?.categoryId ?? '');
          return buildSelectOptions(options.subCategories.filter((s) => categoryOf(s) === String(v.categoryId)), same ? product?.subCategoryId : '', product?.subCategory);
        },
      },
      {
        name: 'brandId',
        label: 'Brand',
        type: 'select',
        options: buildSelectOptions(options.brands, product?.brandId, product?.brand),
      },
      {
        name: 'supplierId',
        label: 'Supplier',
        type: 'select',
        options: buildSelectOptions(options.suppliers, product?.supplierId, product?.supplier),
      },
      {
        name: 'manufacturer',
        label: 'Manufacturer',
        placeholder: 'Who makes it (optional)',
        attrs: { maxLength: 200, autoComplete: 'off' },
      },
      {
        name: 'unitId',
        label: 'Unit',
        type: 'select',
        options: buildSelectOptions(options.units, product?.unitId, product?.unit),
      },
      {
        // H3: part units (1.25 kg). Turning it off is refused while stock is in part units.
        name: 'allowFraction',
        label: 'Sold in',
        type: 'select',
        options: [
          { value: 'false', label: 'Whole units only' },
          { value: 'true', label: 'Part units too (up to 3 decimals: kg, m, L)' },
        ],
      },
      {
        // H3: other units the product is sold or bought in (box of 12).
        name: 'units',
        label: 'Other units',
        type: 'custom',
        fullWidth: true,
        render: ({ value, onChange, values }) => (
          <ProductUnitsEditor
            rows={value || []}
            onChange={onChange}
            units={options.units}
            baseUnitId={values.unitId}
            fractional={values.allowFraction === 'true'}
            problem={unitsProblem(value || [], values.unitId, values.allowFraction === 'true')}
          />
        ),
      },
      {
        name: 'sellingType',
        label: 'Selling type',
        type: 'select',
        options: [NOT_SET, 'Online', 'POS'],
      },
      {
        name: 'slug',
        label: 'Slug',
        placeholder: 'Enter slug',
      },
      {
        name: 'description',
        label: 'Description',
        type: 'textarea',
        fullWidth: true,
      },
      {
        name: 'taxType',
        label: 'Tax type',
        type: 'select',
        options: [NOT_SET, 'Exclusive', 'Inclusive'],
      },
      {
        name: 'tax',
        label: 'Tax',
        type: 'number',
      },
      {
        name: 'hsnCode',
        label: 'HSN code',
        placeholder: '2 to 8 digits, e.g. 0902',
        hint: 'Optional. Printed on GST invoices.',
        attrs: { inputMode: 'numeric', maxLength: 8, pattern: '[0-9]{2,8}', title: '2 to 8 digits, such as 0902 or 61091000.', autoComplete: 'off' },
      },
      {
        name: 'discountType',
        label: 'Discount type',
        type: 'select',
        options: [{ label: 'None', value: '' }, 'Percentage', 'Fixed'],
        // None: no discount, so the value is cleared and turned off.
        alsoSet: (v) => (v ? null : { discountValue: '' }),
      },
      {
        name: 'discountValue',
        label: 'Discount value',
        type: 'number',
        disabled: (v) => !v.discountType,
        placeholder: (v) => (v.discountType === 'Percentage' ? 'Percent off, 0 to 100' : v.discountType === 'Fixed' ? 'Amount off' : 'No discount'),
        attrs: { min: 0 },
      },
      {
        name: 'barcodeSymbology',
        label: 'Barcode symbology',
        type: 'select',
        options: [NOT_SET, 'Code 128', 'Code 39', 'UPC-A'],
      },
      {
        name: 'images',
        label: 'Product pictures',
        type: 'custom',
        ownLabel: true,
        fullWidth: true,
        render: ({ value, onChange, setBusy }) => <ProductImagesField id="ef-images" items={value} onChange={onChange} onBusy={setBusy} />,
      },
    ];

    if (!isSingle) {
      return [
        ...baseFields,
        {
          name: 'variants',
          label: 'Variants',
          type: 'custom',
          fullWidth: true,
          render: ({ value, onChange, values }) => {
            const storeId = variantStore(value);
            const fractional = values.allowFraction === 'true';
            const problems = triedSave ? rowsProblems(value.rows, { columns, fractional, storeId }).byRow : {};
            const merged = { ...serverErrs };
            for (const [k, e] of Object.entries(problems)) merged[k] = { ...(merged[k] || {}), ...e };
            return (
              <VariantRowsEditor
                productId={product?.id}
                rows={value.rows}
                onChange={(rows) => onChange({ ...value, rows })}
                columns={columns}
                defs={defs}
                stores={options.stores}
                storeId={storeId}
                onStoreChange={(sid) => onChange({ ...value, storeId: sid })}
                fractional={fractional}
                problems={merged}
                tax={{ rate: values.tax, type: values.taxType, pricesIncludeTax }}
                canAdjust={canAdjust}
              />
            );
          },
        },
      ];
    }

    return [
      ...baseFields,
      {
        name: 'sku',
        label: 'SKU',
        placeholder: 'Enter SKU',
      },
      {
        name: 'itemBarcode',
        label: 'Item barcode',
        placeholder: 'Enter barcode',
      },
      {
        name: 'price',
        label: 'Selling price',
        type: 'number',
      },
      {
        name: 'cost',
        label: 'Purchase price',
        type: 'number',
        hint: 'Per base unit, as in purchases.',
        attrs: { min: 0 },
      },
      {
        name: 'mrp',
        label: 'MRP',
        type: 'number',
        placeholder: 'Printed maximum retail price, tax included (optional)',
        warn: (v) =>
          mrpWarning({ price: v.price, mrp: v.mrp, mrpPack: v.mrpPack, taxRate: v.tax, taxType: v.taxType, pricesIncludeTax }, formatCurrency),
      },
      {
        name: 'mrpPack',
        label: 'MRP is for how many units',
        type: 'number',
        placeholder: '1 (10 for a strip of 10 tablets)',
      },
      {
        name: 'storeId',
        label: 'Store',
        type: 'select',
        options: buildSelectOptions(options.stores, inventories[0]?.storeId),
        // The stock and alert shown are the chosen store's.
        alsoSet: (v) => {
          const at = inventories.find((inv) => String(inv.storeId) === String(v));
          return { quantityAlert: at?.quantityAlert ?? 0 };
        },
      },
      {
        // Read-only: stock changes go through Stock Adjustments, with a reason.
        name: 'stockView',
        label: 'Stock',
        type: 'custom',
        render: ({ values }) => {
          const at = inventories.find((inv) => String(inv.storeId) === String(values.storeId));
          return (
            <div className="flex min-h-10 flex-wrap items-center gap-x-2 text-sm">
              <span className="font-medium tabular-nums">{values.storeId ? `${fmtQty(Number(at?.qty) || 0)} in this store` : 'Choose a store'}</span>
              {canAdjust && values.storeId && (
                <Link
                  to={`/stock-adjustments?product=${product?.id}&variant=${primaryVariant?.id}&store=${values.storeId}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-0.5 text-primary hover:underline"
                >
                  Adjust stock <ExternalLink className="size-3" aria-hidden="true" />
                  <span className="sr-only"> (opens in a new tab)</span>
                </Link>
              )}
              <span className="w-full text-xs text-gray-500">Changed only in Stock Adjustments, with a reason.</span>
            </div>
          );
        },
      },
      {
        name: 'quantityAlert',
        label: 'Low-stock alert',
        type: 'number',
        disabled: (v) => !v.storeId,
        attrs: { min: 0 },
      },
      {
        name: 'manufacturedDate',
        label: 'Manufactured date',
        type: 'date',
        attrs: { max: todayInShop() },
        warn: (v) => editDateProblems(v).manufacturedDate,
      },
      {
        name: 'expiryDate',
        label: 'Expiry date',
        type: 'date',
        // A past expiry date is allowed on an edit (old stock), with a warning.
        warn: (v) => {
          const p = editDateProblems(v);
          return p.expiryDate || p.expiryWarning;
        },
      },
    ];
  }, [options, isSingle, pricesIncludeTax, product, inventories, primaryVariant, columns, defs, triedSave, serverErrs, canAdjust]); // eslint-disable-line react-hooks/exhaustive-deps -- variantStore reads options

  const handleSubmit = async (values) => {
    if (!product?.id) {
      throw new Error('Product record is missing an id.');
    }
    setServerErrs({});

    const dates = editDateProblems(values);
    if (isSingle && (dates.manufacturedDate || dates.expiryDate)) {
      throw new Error(dates.manufacturedDate || dates.expiryDate);
    }

    const unitRows = values.units || [];
    const problem = unitsProblem(unitRows, values.unitId, values.allowFraction === 'true');
    if (problem) {
      throw new Error(problem);
    }

    let variants;
    let rows = [];
    if (isSingle) {
      variants = singleVariantPayload(product, values, inventories);
    } else {
      rows = values.variants.rows;
      const storeId = variantStore(values.variants);
      setTriedSave(true);
      const check = rowsProblems(rows, { columns, fractional: values.allowFraction === 'true', storeId });
      if (check.message) throw new Error(check.message);
      const removed = rows.filter((r) => r.removed && r.id);
      if (removed.length) {
        const ok = await confirm({
          title: removed.length === 1 ? 'Remove 1 variant?' : `Remove ${removed.length} variants?`,
          body: 'They disappear from the checkout, stock lists and the online shop. Past sales, purchases and reports keep them.',
          confirmLabel: 'Remove and save',
          destructive: true,
        });
        if (!ok) {
          const stop = new Error('Not saved.');
          stop.cancelled = true;
          throw stop;
        }
      }
      variants = variantsPayload(rows, storeId);
    }

    const payload = {
      name: values.name.trim(),
      description: values.description || '',
      status: values.status || product.status || 'Active',
      categoryId: values.categoryId || null,
      subCategoryId: values.subCategoryId || null,
      brandId: values.brandId || null,
      unitId: values.unitId || null,
      productType: product.productType,
      taxType: values.taxType || null,
      tax: values.tax === '' ? null : Number(values.tax),
      hsnCode: String(values.hsnCode || '').trim() || null,
      discountType: values.discountType || null,
      discountValue: !values.discountType || values.discountValue === '' ? null : Number(values.discountValue),
      warranties: product.warranties || null,
      manufacturer: String(values.manufacturer || '').trim(),
      barcodeSymbology: values.barcodeSymbology || product.barcodeSymbology || null,
      sellingType: values.sellingType || null,
      // Left out when nothing changed: the server keeps the pictures.
      images: sameList(values.images, picturesOf(product)) ? undefined : await uploadProductPictures(values.images),
      supplierId: values.supplierId || null,
      slug: values.slug || null,
      allowFraction: values.allowFraction === 'true',
      // Sent only when the product came with its units: left out, the
      // server keeps them (a partial product never wipes them).
      units: Array.isArray(product.units) ? unitsPayload(unitRows) : undefined,
      variants,
    };

    // A price above MRP is refused by the server (409 ABOVE_MRP, its
    // message names the price and the MRP).
    try {
      return await api.put(`/api/products/${product.id}`, payload);
    } catch (err) {
      if (err?.fields?.images) {
        forgetUploads(values.images);
        throw new Error(err.fields.images);
      }
      if (!isSingle) setServerErrs(serverRowErrors(err?.fields, rows, columns));
      throw err;
    }
  };

  if (!product) {
    return <div className="text-sm text-gray-600">No product selected.</div>;
  }

  if (isLoading) {
    return <div className="text-sm text-gray-600">Loading product options...</div>;
  }

  return (
    <div className="space-y-4">
      <EntityForm
        initialValues={initialValues}
        fields={fields}
        submitLabel="Save Product"
        onSubmit={handleSubmit}
        onSuccess={onSaved}
        onCancel={onCancel}
      />
    </div>
  );
}
