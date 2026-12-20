import React, { useEffect, useMemo, useState } from 'react';
import { api } from '../../services/api';
import { loadLists } from '../../services/lists';
import { useShopSettings } from '../../hooks/useShopSettings';
import { formatCurrency, todayInShop } from '../../lib/format';
import { dateProblems } from '../../lib/productDates';
import { mrpBody, mrpPackBody, mrpWarning } from '../../lib/mrp';
import EntityForm from './EntityForm';
import ProductUnitsEditor from './ProductUnitsEditor';
import { imageChange } from '../../lib/productPayload';
import { unitRowsFromProduct, unitsPayload, unitsProblem } from '../../lib/productUnits';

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

const buildVariantsPayload = (product, values) => {
  const variants = getProductVariants(product).map((variant) => ({
    _id: variant._id || variant.id,
    sku: variant.sku || '',
    itemBarcode: variant.itemBarcode || '',
    price: Number(variant.price || 0),
    cost: Number(variant.cost || 0),
    weight: Number(variant.weight || 0),
    attributes: variant.attributes || {},
    // Sent back as they are: left out, the server would clear them.
    expiryDate: variant.expiryDate || null,
    manufacturedDate: variant.manufacturedDate || null,
    inventories: getInventories(variant),
  }));

  if (product?.productType === 'single' && variants[0]) {
    const storeId = values.storeId || variants[0].inventories?.[0]?.storeId || '';
    const updatedInventory = storeId
      ? {
          storeId,
          qty: values.quantity === '' ? variants[0].inventories?.[0]?.qty || 0 : Number(values.quantity),
          quantityAlert:
            values.quantityAlert === ''
              ? variants[0].inventories?.[0]?.quantityAlert || 0
              : Number(values.quantityAlert),
        }
      : null;

    variants[0] = {
      ...variants[0],
      sku: values.sku || variants[0].sku,
      itemBarcode: values.itemBarcode || variants[0].itemBarcode,
      price: values.price === '' ? variants[0].price : Number(values.price),
      manufacturedDate: values.manufacturedDate || null,
      expiryDate: values.expiryDate || null,
      mrp: mrpBody(values.mrp), // other variants leave mrp out: the server keeps theirs
      mrpPack: mrpPackBody(values.mrpPack),
    };

    if (updatedInventory) {
      const existingInventories = Array.isArray(variants[0].inventories)
        ? [...variants[0].inventories]
        : [];
      const index = existingInventories.findIndex((inv) => String(inv.storeId) === String(updatedInventory.storeId));
      if (index >= 0) {
        existingInventories[index] = { ...existingInventories[index], ...updatedInventory };
      } else {
        existingInventories.push(updatedInventory);
      }
      variants[0].inventories = existingInventories;
    }
  }

  return variants;
};

export default function EditProductForm({ product, onSaved, onCancel }) {
  const [options, setOptions] = useState({
    categories: [],
    brands: [],
    units: [],
    stores: [],
    subCategories: [],
    suppliers: [],
  });
  const [isLoading, setIsLoading] = useState(true);
  const { settings } = useShopSettings();
  const pricesIncludeTax = settings?.pricesIncludeTax;

  useEffect(() => {
    let isActive = true;
    const fetchOptions = async () => {
      const [categories, brands, units, stores, subCategories, suppliers] = await loadLists([
        '/api/categories', '/api/brands', '/api/units', '/api/stores', '/api/sub-categories', '/api/suppliers',
      ]);
      if (!isActive) return;
      setOptions({ categories, brands, units, stores, subCategories, suppliers });
      setIsLoading(false);
    };

    fetchOptions();
    return () => {
      isActive = false;
    };
  }, []);

  // Kept between renders: new objects here would be new starting values,
  // and the form would drop what the user has chosen so far.
  const primaryVariant = useMemo(() => getProductVariants(product)[0] || {}, [product]);
  const inventories = useMemo(() => getInventories(primaryVariant), [primaryVariant]);
  const isSingle = product?.productType === 'single';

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
      image: product?.image || '',
      sku: primaryVariant?.sku || '',
      itemBarcode: primaryVariant?.itemBarcode || '',
      price: primaryVariant?.price ?? '',
      mrp: primaryVariant?.mrp ?? '',
      mrpPack: primaryVariant?.mrpPack ?? 1,
      quantity: primaryInventory?.qty ?? '',
      quantityAlert: primaryInventory?.quantityAlert ?? '',
      storeId: primaryInventory?.storeId || '',
      manufacturedDate: primaryVariant?.manufacturedDate || '',
      expiryDate: primaryVariant?.expiryDate || '',
      allowFraction: String(!!product?.allowFraction),
      units: unitRowsFromProduct(product), // H3: other units
    };
  }, [product, primaryVariant, inventories]);

  const fields = useMemo(() => {
    const baseFields = [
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
        name: 'image',
        label: 'Product image',
        type: 'image',
        fullWidth: true,
      },
    ];

    if (!isSingle) {
      return baseFields;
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
        label: 'Price',
        type: 'number',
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
        required: true,
        options: buildSelectOptions(options.stores, inventories[0]?.storeId),
        // The quantity and alert shown are the chosen store's.
        alsoSet: (v) => {
          const at = inventories.find((inv) => String(inv.storeId) === String(v));
          return { quantity: at?.qty ?? 0, quantityAlert: at?.quantityAlert ?? 0 };
        },
      },
      {
        name: 'quantity',
        label: 'Quantity',
        type: 'number',
      },
      {
        name: 'quantityAlert',
        label: 'Quantity alert',
        type: 'number',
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
  }, [options, isSingle, pricesIncludeTax, product, inventories]);

  const handleSubmit = (values) => {
    if (!product?.id) {
      return Promise.reject(new Error('Product record is missing an id.'));
    }

    const dates = editDateProblems(values);
    if (dates.manufacturedDate || dates.expiryDate) {
      return Promise.reject(new Error(dates.manufacturedDate || dates.expiryDate));
    }

    const unitRows = values.units || [];
    const problem = unitsProblem(unitRows, values.unitId, values.allowFraction === 'true');
    if (problem) {
      return Promise.reject(new Error(problem));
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
      barcodeSymbology: values.barcodeSymbology || product.barcodeSymbology || null,
      sellingType: values.sellingType || null,
      image: imageChange(values.image, product.image),
      supplierId: values.supplierId || null,
      slug: values.slug || null,
      allowFraction: values.allowFraction === 'true',
      // Sent only when the product came with its units: left out, the
      // server keeps them (a partial product never wipes them).
      units: Array.isArray(product.units) ? unitsPayload(unitRows) : undefined,
      variants: buildVariantsPayload(product, values),
    };

    // A price above MRP is refused by the server (409 ABOVE_MRP, its
    // message names the price and the MRP).
    return api.put(`/api/products/${product.id}`, payload);
  };

  if (!product) {
    return <div className="text-sm text-gray-600">No product selected.</div>;
  }

  if (isLoading) {
    return <div className="text-sm text-gray-600">Loading product options...</div>;
  }

  return (
    <div className="space-y-4">
      {!isSingle && (
        <div className="rounded-lg border border-gray-200 bg-gray-50 px-3 py-2 text-xs text-gray-600">
          This product uses multiple variants. Only core product details can be edited here.
        </div>
      )}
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
