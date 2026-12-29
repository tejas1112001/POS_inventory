import { toast } from '../../shared/toast/store';
import React, { useState, useEffect, useRef } from 'react';
import FormFooter from '../components/forms/FormFooter';
import FormPageLayout, { FormCard, FormBody } from '../components/forms/FormPageLayout';
import FormStepper from '../components/forms/FormStepper';
import { useFormWizard, FORM_STEPS } from '../hooks/useFormWizard';
import { useNavigate } from 'react-router-dom';
import QuickAddDialog from '../components/forms/QuickAddDialog';
import { brandConfig, categoryConfig, subCategoryConfig, supplierConfig, unitConfig } from './recordConfigs';
import StoreModal from '../components/forms/StoreModal';
import { usePos } from '../hooks/usePos';
import { usePermission } from '../hooks/usePermission';
import { api } from '../services/api';
import { loadLists } from '../services/lists';
import { useShopSettings } from '../hooks/useShopSettings';
import { useModules } from '../hooks/useModules';
import { formatCurrency, todayInShop } from '../lib/format';
import { dateProblems, laterOf, nextDay } from '../lib/productDates';
import { mrpBody, mrpPackBody, mrpWarning } from '../lib/mrp';
import { qtyStep, roundQty } from '../lib/qty';
import { checkWizard, formValues, stepClass } from '../lib/wizard';
import { unitsPayload, unitsProblem } from '../lib/productUnits';
import ProductUnitsEditor from '../components/forms/ProductUnitsEditor';
import { IMAGE_ACCEPT } from '../lib/imageCheck';
import { PHOTO_RULES_TEXT, preparePhoto } from '../lib/imageShrink';
import {
  ArrowLeftIcon,
  ArrowPathIcon,
  ChevronUpIcon,
  InformationCircleIcon,
  LifebuoyIcon,
  PhotoIcon,
  ListBulletIcon,
  PlusCircleIcon,
  XMarkIcon
} from '@heroicons/react/24/outline';

// PickField: a select with "+ Add New" (a quick-add popup) by its label.
function PickField({ id, label, required, value, onChange, items, placeholder = 'Select', disabled, onAdd }) {
  return (
    <div>
      <div className="flex items-center justify-between mb-1">
        <label htmlFor={id} className="block text-sm font-medium text-gray-700">
          {label} {required && <span className="text-red-500">*</span>}
        </label>
        {onAdd && (
          <button type="button" onClick={onAdd} className="flex items-center text-black text-sm" aria-label={`Add new ${label.toLowerCase()}`}>
            <PlusCircleIcon className="w-4 h-4 mr-1" aria-hidden="true" />
            Add New
          </button>
        )}
      </div>
      <select
        id={id}
        name={id}
        className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500 disabled:bg-gray-100 disabled:text-gray-500"
        required={required}
        disabled={disabled}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      >
        <option value="">{placeholder}</option>
        {items.map((it) => (
          <option key={it.id} value={it.id}>
            {it.name}
          </option>
        ))}
      </select>
    </div>
  );
}

const AddProduct = () => {
  const [showStoreModal, setShowStoreModal] = useState(false);
  const [storeId, setStoreId] = useState('');
  // "+ Add New" next to Category, Sub Category, Brand and Unit: which
  // quick-add popup is open (null: none). The new record is selected.
  const [quickAdd, setQuickAdd] = useState(null);
  const [categoryId, setCategoryId] = useState('');
  const [subCategoryId, setSubCategoryId] = useState('');
  const [brandId, setBrandId] = useState('');
  const [categories, setCategories] = useState([]);
  const [brands, setBrands] = useState([]);
  const [units, setUnits] = useState([]);
  const [stores, setStores] = useState([]);
  const [subCategories, setSubCategories] = useState([]);
  const { currentUser } = usePos();
  const { hasPermission } = usePermission();
  const [showSupplierModal, setShowSupplierModal] = useState(false);
  // The chosen supplier; one added with "+ Add New" is selected.
  const [supplierId, setSupplierId] = useState('');
  const { currentStep, goNext, goBack, goToStep } = useFormWizard(4);
  const { settings } = useShopSettings();
  // Warnings for a price above its MRP, by row ('single', 1, 2). The
  // server refuses to save such a price (pharmacy plan §6.2).
  const [mrpWarn, setMrpWarn] = useState({});
  const checkMrp = (form) => {
    const val = (n) => form.elements.namedItem(n)?.value ?? '';
    const tax = { taxType: val('taxType'), taxRate: val('tax'), pricesIncludeTax: settings?.pricesIncludeTax };
    const w = {};
    const single = mrpWarning({ price: val('price'), mrp: val('mrp'), mrpPack: val('mrpPack'), ...tax }, formatCurrency);
    if (single) w.single = single;
    for (let i = 1; form.elements.namedItem(`variantPrice${i}`); i++) {
      const m = mrpWarning({ price: val(`variantPrice${i}`), mrp: val(`variantMrp${i}`), ...tax }, formatCurrency);
      if (m) w[i] = m;
    }
    setMrpWarn(w);
  };
  const formRef = useRef(null);
  // The variant rows of a variable product. Inputs are named by position
  // (variantSKU1, variantSKU2, …), so a removed row's neighbours move up.
  const nextRowId = useRef(3);
  const [variantRows, setVariantRows] = useState(() => [{ id: 1 }, { id: 2 }]);
  // The chosen Variant Attribute (Color, Size, Material): new rows start with it.
  const [variantAttr, setVariantAttr] = useState('');
  const addVariantRow = (after) =>
    setVariantRows((rows) => {
      const row = { id: nextRowId.current++ };
      const at = after == null ? rows.length : rows.findIndex((r) => r.id === after) + 1;
      return [...rows.slice(0, at), row, ...rows.slice(at)];
    });
  const removeVariantRow = (id) => setVariantRows((rows) => (rows.length > 1 ? rows.filter((r) => r.id !== id) : rows));
  // The warnings follow the rows when one is added or removed.
  useEffect(() => {
    if (formRef.current) checkMrp(formRef.current);
  }, [variantRows]); // eslint-disable-line react-hooks/exhaustive-deps -- checkMrp reads the form
  // The − and + next to a variant's quantity.
  const bumpQty = (e, delta) => {
    const input = e.currentTarget.parentElement.querySelector('input');
    if (!input) return;
    input.value = String(Math.max(0, (Number(input.value) || 0) + delta));
  };
  
  const navigate = useNavigate();  
  const { hasModule } = useModules();
  // Barcode "Generate": the server gives the next free in-store EAN-13 when
  // the product is saved (Barcode labels module), so codes never clash.
  const canGenerateBarcode = hasModule('barcode_labels');
  const [generateBarcode, setGenerateBarcode] = useState(false);
  // Discount: "" is None (no discount), which leaves the value off.
  const [discountType, setDiscountType] = useState('');
  const [productType, setProductType] = useState('single');
  // H3: sold in part units (kg, metres, litres): stock and sales take 3 decimals.
  const [allowFraction, setAllowFraction] = useState(false);
  // H3: the product's unit (stock is kept in it) and its other units.
  const [baseUnitId, setBaseUnitId] = useState('');
  const [unitRows, setUnitRows] = useState([]);
  const unitsError = unitsProblem(unitRows, baseUnitId, allowFraction);
  const [selectedImages, setSelectedImages] = useState([]);
  // The picture's problem: a failed check here or the server's message.
  const [imageError, setImageError] = useState('');
  // A chosen photo is being made ready; saving waits for it.
  const [imageBusy, setImageBusy] = useState(false);
  const [suppliers, setSuppliers] = useState([]);
  const [customFields, setCustomFields] = useState({
    warranties: false,
    manufacturer: false,
    expiry: false
  });
  // Manufacturing and expiry dates (only while their fields are shown).
  const [dates, setDates] = useState({ manufacturedDate: '', expiryDate: '' });
  const today = todayInShop();
  const dateErr = dateProblems({
    manufacturedDate: customFields.manufacturer ? dates.manufacturedDate : '',
    expiryDate: customFields.expiry ? dates.expiryDate : '',
    today,
    isNew: true,
  });

  useEffect(() => {
    const fetchOptions = async () => {
      const [cats, brandList, unitList, storeList, subCats, supplierList] = await loadLists([
        '/api/categories', '/api/brands', '/api/units', '/api/stores', '/api/sub-categories', '/api/suppliers',
      ]);
      setCategories(cats);
      setBrands(brandList);
      setUnits(unitList);
      setStores(storeList);
      setSubCategories(subCats);
      setSuppliers(supplierList);
    };
    fetchOptions();
  }, []);
  const generateSKU = () => {
    const randomNumber = Math.floor(Math.random() * 1000000); // Generates random number between 0-999999
    return `SK${randomNumber}`;
  };
  const handleSupplierCreated = (newSupplier) => {
    setSuppliers(prevSuppliers => [...prevSuppliers, newSupplier]);
    setSupplierId(String(newSupplier.id));
  };
  
  const can = (module) => hasPermission(module, 'create');
  // Only the chosen category's sub-categories (the server refuses others).
  const categorySubs = subCategories.filter((sc) => String(sc.category_id ?? sc.categoryId) === String(categoryId));
  const byName = (a, b) => String(a.name).localeCompare(String(b.name));
  // A record made in a quick-add popup joins its list and is selected.
  const created = {
    category: (c) => {
      setCategories((list) => [...list, c].sort(byName));
      setCategoryId(String(c.id));
      setSubCategoryId('');
    },
    subcategory: (sc) => {
      setSubCategories((list) => [...list, sc]);
      setCategoryId(String(sc.category_id ?? sc.categoryId));
      setSubCategoryId(String(sc.id));
    },
    brand: (b) => {
      setBrands((list) => [...list, b].sort(byName));
      setBrandId(String(b.id));
    },
    unit: (u) => {
      setUnits((list) => [...list, u].sort(byName));
      setBaseUnitId(String(u.id));
    },
  };
  const quickConfigs = {
    category: categoryConfig,
    subcategory: subCategoryConfig(categories),
    brand: brandConfig,
    unit: unitConfig,
  };
  const handleStoreCreated = (newStore) => {
    setStores(prevStores => [...prevStores, newStore]);
    setStoreId(String(newStore.id));
    setShowStoreModal(false);
  };
  const handleSubmit = async (e) => {
    e.preventDefault();
    if (imageBusy) return;
    if (!checkWizard(e.target, goToStep)) return;
    if (unitsError) {
      goToStep(1);
      toast.error(unitsError);
      return;
    }
    if (dateErr.manufacturedDate || dateErr.expiryDate) {
      goToStep(3);
      toast.error(dateErr.manufacturedDate || dateErr.expiryDate);
      return;
    }

    try {
      const data = formValues(e.target);
      
      // Convert image to base64 if exists
      if (selectedImages.length > 0) {
        data.image = selectedImages[0];
      }
      
      if (!currentUser || !currentUser.id) throw new Error('Current user ID not found');
      data.createdBy = currentUser.id;
      
      // Build variants array based on product type
      let variants = [];
      
      if (data.productType === 'single') {
        variants = [{
          sku: data.sku,
          itemBarcode: data.itemBarcode || '',
          price: parseFloat(data.price) || 0,
          mrp: mrpBody(data.mrp),
          mrpPack: mrpPackBody(data.mrpPack),
          cost: parseFloat(data.cost) || 0,
          weight: 0,
          attributes: {},
          expiryDate: data.expiryDate || null,
          manufacturedDate: data.manufacturedDate || null,
          inventories: [{
            storeId: data.storeId,
            qty: roundQty(data.quantity),
            quantityAlert: roundQty(data.quantityAlert)
          }]
        }];
      } else if (data.productType === 'variable') {
        // Every row, in order; a row left completely empty is skipped.
        for (let index = 1; index <= variantRows.length; index++) {
          const val = (k) => String(data[`${k}${index}`] ?? '').trim();
          if (['variantValue', 'variantSKU', 'variantQuantity', 'variantCost', 'variantPrice', 'variantMrp'].every((k) => !val(k))) continue;
          const attr = val('variantAttribute') || variantAttr;
          if (val('variantValue') && !attr) {
            goToStep(1);
            toast.error(`Variant row ${index}: choose the Variant Attribute or type the Variation (Color, Size…).`);
            return;
          }
          variants.push({
            sku: val('variantSKU'),
            itemBarcode: '',
            price: parseFloat(data[`variantPrice${index}`]) || 0,
            mrp: mrpBody(data[`variantMrp${index}`]),
            cost: parseFloat(data[`variantCost${index}`]) || 0,
            weight: 0,
            attributes: val('variantValue') ? { [attr]: val('variantValue') } : {},
            expiryDate: data.expiryDate || null,
            manufacturedDate: data.manufacturedDate || null,
            inventories: [{
              storeId: data.storeId,
              qty: roundQty(data[`variantQuantity${index}`]),
              quantityAlert: roundQty(data.quantityAlert)
            }]
          });
        }
        if (!variants.length) {
          goToStep(1);
          toast.error('Fill in at least one variant row.');
          return;
        }
      }
      
      // Create product with variants in a single request
      const productData = {
        name: data.name,
        description: data.description,
        categoryId: data.categoryId,
        subCategoryId: data.subCategoryId,
        brandId: data.brandId,
        unitId: data.unitId,
        productType: data.productType,
        taxType: data.taxType,
        tax: data.tax,
        hsnCode: (data.hsnCode || '').trim() || null,
        createdBy: data.createdBy,
        discountType: data.discountType || null,
        discountValue: data.discountType ? data.discountValue : null,
        // The chosen warranty (data.warranties is only the tick box that shows it).
        warranties: data.warranty || null,
        // The maker's name, when its field is shown.
        manufacturer: customFields.manufacturer ? (data.manufacturerName || '').trim() || null : null,
        barcodeSymbology: data.barcodeSymbology,
        sellingType: data.sellingType,
        image: data.image,
        variants: variants,
        allowFraction,
        units: unitsPayload(unitRows),
        supplierId: data.supplierId,
        slug: data.slug,
        generateBarcode: generateBarcode && !(data.itemBarcode || '').trim()
      };
      if (data.productType === 'single') {
        productData.sku = data.sku;
        productData.price = data.price;
        productData.quantity = data.quantity;
        productData.storeId = data.storeId;
        productData.itemBarcode = data.itemBarcode;
        productData.quantityAlert = data.quantityAlert;
      }
      
      await api.post('/api/products', productData, { quiet: true });
      toast.success('Product added.');
      navigate('/products');
    } catch (error) {
      // The server names the failed rule per field; the picture's message
      // goes under the picture.
      if (error?.fields?.image) {
        setImageError(error.fields.image);
        goToStep(2);
      }
      toast.error(error?.fields?.image || error?.message || 'The product could not be saved. Try again.');
    }
};

  // One picture per product (the server keeps one). A photo over the
  // server's limits is made smaller; what cannot be used gets a message.
  const handleImageUpload = async (e) => {
    const input = e.target;
    const file = input.files?.[0];
    input.value = ''; // choosing the same file again re-runs the checks
    if (!file) return;
    setImageBusy(true);
    const { dataUrl, problem = '' } = await preparePhoto(file);
    setImageBusy(false);
    setImageError(problem);
    if (dataUrl) setSelectedImages([dataUrl]);
  };

  const removeImage = (index) => {
    setSelectedImages(prev => prev.filter((_, i) => i !== index));
  };

  const toggleCustomField = (field) => {
    setCustomFields(prev => ({ ...prev, [field]: !prev[field] }));
  };

  return (
    <FormPageLayout>

      {/* Only onChange, never onInput: a dropdown sends "input" before "change".
          Saving state on "input" drew the form again in between, which put the
          dropdown back to its old value before its own onChange could read it. */}
      <form ref={formRef} className="flex min-h-0 flex-1 flex-col" onSubmit={handleSubmit} onChange={(e) => checkMrp(e.currentTarget)} noValidate>
        <FormCard>
          <FormBody>
            <FormStepper
              steps={FORM_STEPS.product}
              currentStep={currentStep}
              onStepClick={goToStep}
            />

          <div data-step="0" className={stepClass(currentStep, 0)}>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              <div>
                <div className="flex items-center justify-between mb-1">
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Store <span className="text-red-500">*</span>
                  </label>
                  <button 
                  type="button" 
                  onClick={() => setShowStoreModal(true)}
                  className="flex items-center text-black text-sm"
                >
                  <PlusCircleIcon className="w-4 h-4 mr-1" />
                  Add New
                </button>
              </div>
                <select 
                  name="storeId" 
                  aria-label="Store"
                  value={storeId}
                  onChange={(e) => setStoreId(e.target.value)}
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  required
                >
                  <option value="">Select</option>
                  {stores.map(store => (
                    <option key={store.id} value={store.id}>{store.name}</option>
                  ))}
                </select>
              </div>
              
              <div>
                <div className="flex items-center justify-between mb-1">
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Supplier
                  </label>
                  {hasPermission('suppliers', 'create') && (
                    <button
                      type="button"
                      onClick={() => setShowSupplierModal(true)}
                      className="flex items-center text-black text-sm"
                      aria-label="Add new supplier"
                    >
                      <PlusCircleIcon className="w-4 h-4 mr-1" aria-hidden="true" />
                      Add New
                    </button>
                  )}
                </div>
                <select
                  name="supplierId"
                  aria-label="Supplier"
                  value={supplierId}
                  onChange={(e) => setSupplierId(e.target.value)}
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                >
                  <option value="">Select supplier</option>
                  {suppliers.map(supplier => (
                    <option key={supplier.id} value={supplier.id}>{supplier.name}</option>
                  ))}
                </select>
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Product Name <span className="text-red-500">*</span>
                </label>
                <input 
                  name="name"
                  type="text" 
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  placeholder="Enter product name"
                  required
                />
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Slug
                </label>
                <input 
                  name="slug"
                  type="text" 
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  placeholder="Enter slug"
                />
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  SKU <span className="text-red-500">*</span>
                </label>
                <div className="flex">
                  <input 
                    name="sku"
                    type="text" 
                    className="w-full px-3 py-2 border border-gray-600 rounded-l-lg focus:ring-blue-500 focus:border-blue-500"
                    placeholder="Enter SKU"
                  />
                  <button type="button" className="px-4 py-2 bg-primary bg-primary-gradient text-primary-foreground rounded-r-lg hover:brightness-95"
                  onClick={(e) => {
                    const skuInput = e.target.closest('div').querySelector('input[name="sku"]');
                    skuInput.value = generateSKU();
                  }}>
                    Generate
                  </button>
                </div>
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Selling Type <span className="text-red-500">*</span>
                </label>
                <select name="sellingType" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500" required>
                  <option value="">Select</option>
                  <option value="Online">Online</option>
                  <option value="POS">POS</option>
                </select>
              </div>
              
              <PickField
                id="categoryId"
                label="Category"
                required
                value={categoryId}
                onChange={(v) => {
                  setCategoryId(v);
                  setSubCategoryId(''); // sub-categories belong to one category
                }}
                items={categories}
                onAdd={can('categories') ? () => setQuickAdd('category') : null}
              />

              <PickField
                id="subCategoryId"
                label="Sub Category"
                value={subCategoryId}
                onChange={setSubCategoryId}
                items={categorySubs}
                placeholder={categoryId ? (categorySubs.length ? 'Select' : 'None yet for this category') : 'Choose the category first'}
                disabled={!categoryId}
                onAdd={can('categories') ? () => setQuickAdd('subcategory') : null}
              />

              <PickField
                id="brandId"
                label="Brand"
                value={brandId}
                onChange={setBrandId}
                items={brands}
                onAdd={can('brands') ? () => setQuickAdd('brand') : null}
              />

              <PickField
                id="unitId"
                label="Unit"
                value={baseUnitId}
                onChange={setBaseUnitId}
                items={units}
                onAdd={can('units') ? () => setQuickAdd('unit') : null}
              />
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Barcode Symbology
                </label>
                <select name="barcodeSymbology" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500">
                  <option value="">Select</option>
                  <option value="Code 128">Code 128</option>
                  <option value="Code 39">Code 39</option>
                  <option value="UPC-A">UPC-A</option>
                </select>
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Item Barcode
                </label>
                <div className="flex">
                  <input 
                    name="itemBarcode"
                    type="text" 
                    className={`w-full px-3 py-2 border border-gray-600 focus:ring-blue-500 focus:border-blue-500 ${canGenerateBarcode ? 'rounded-l-lg' : 'rounded-lg'}`}
                    placeholder={generateBarcode ? 'Assigned when the product is saved' : 'Enter or scan a barcode'}
                    maxLength={64}
                    aria-describedby="itemBarcodeHint"
                    onInput={(e) => e.currentTarget.value && setGenerateBarcode(false)}
                  />
                  {canGenerateBarcode && (
                    <button
                      type="button"
                      className="px-4 py-2 bg-primary bg-primary-gradient text-primary-foreground rounded-r-lg hover:brightness-95"
                      aria-pressed={generateBarcode}
                      onClick={(e) => {
                        const input = e.currentTarget.closest('div').querySelector('input[name="itemBarcode"]');
                        if (input) input.value = '';
                        setGenerateBarcode(true);
                      }}
                    >
                      Generate
                    </button>
                  )}
                </div>
                <p id="itemBarcodeHint" className="mt-1 text-xs text-gray-500">
                  {generateBarcode
                    ? 'A new in-store barcode (EAN-13) is given when you save. Type a code to use your own instead.'
                    : canGenerateBarcode
                      ? 'Leave empty for no barcode, or press Generate for a new in-store barcode.'
                      : 'Optional.'}
                </p>
              </div>
            </div>
            
            <div className="mt-6">
              <label className="block text-sm font-medium text-gray-700 mb-2">
                Description
              </label>
              <textarea 
                name="description"
                className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500 min-h-[150px]"
                placeholder="Enter product description"
              ></textarea>
              <p className="text-sm text-gray-500 mt-1">Maximum 60 Words</p>
            </div>
          </div>

          <div data-step="1" className={stepClass(currentStep, 1)}>
            <div className="mb-6">
              <label className="block text-sm font-medium text-gray-700 mb-3">
                Product Type <span className="text-red-500">*</span>
              </label>
              <div className="flex space-x-4">
                <label className="flex items-center">
                  <input
                    type="radio"
                    name="productType"
                    value="single"
                    className="h-4 w-4 text-blue-600 focus:ring-blue-500"
                    checked={productType === 'single'}
                    onChange={() => setProductType('single')}
                  />
                  <span className="ml-2 text-gray-700">Single product</span>
                </label>
                <label className="flex items-center">
                  <input
                    type="radio"
                    name="productType"
                    value="variable"
                    className="h-4 w-4 text-blue-600 focus:ring-blue-500"
                    checked={productType === 'variable'}
                    onChange={() => setProductType('variable')}
                  />
                  <span className="ml-2 text-gray-700">Variable product</span>
                </label>
              </div>
            </div>
            
            <label className="mb-4 flex items-start gap-2 text-sm text-gray-700">
              <input
                type="checkbox"
                className="mt-0.5 h-4 w-4"
                checked={allowFraction}
                onChange={(e) => setAllowFraction(e.target.checked)}
              />
              <span>
                Sold in part units (by weight, length or volume)
                <span className="block text-xs text-gray-500">Stock and sales take up to 3 decimals, for example 1.25 kg. Leave off for items sold by the piece.</span>
              </span>
            </label>

            <div className="mb-6">
              <span className="block text-sm font-medium text-gray-700 mb-1">Other units</span>
              <ProductUnitsEditor
                rows={unitRows}
                onChange={setUnitRows}
                units={units}
                baseUnitId={baseUnitId}
                fractional={allowFraction}
                problem={unitsError}
              />
            </div>

            {productType === 'single' ? (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Quantity <span className="text-red-500">*</span>
                  </label>
                  <input 
                    name="quantity"
                    type="number" 
                    
                    step={qtyStep(allowFraction)} min="0" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                    placeholder="Enter quantity"
                    required
                  />
                </div>
                
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Price <span className="text-red-500">*</span>
                  </label>
                  <input 
                    name="price"
                    type="number" 
                    
                    step="0.01" min="0"className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                    placeholder="Enter price"
                    required
                  />
                </div>

                <div>
                  <label htmlFor="cost" className="block text-sm font-medium text-gray-700 mb-1">
                    Purchase Price
                  </label>
                  <input
                    id="cost"
                    name="cost"
                    type="number"
                    step="0.01" min="0" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                    placeholder="What you pay for one unit (optional)"
                  />
                </div>

                <div>
                  <label htmlFor="mrp" className="block text-sm font-medium text-gray-700 mb-1">
                    MRP
                  </label>
                  <input
                    id="mrp"
                    name="mrp"
                    type="number"
                    step="0.01" min="0" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                    placeholder="Printed maximum retail price, tax included (optional)"
                    aria-describedby="mrpWarn"
                  />
                  {mrpWarn.single && <p id="mrpWarn" className="mt-1 text-xs text-danger">{mrpWarn.single}</p>}
                </div>

                <div>
                  <label htmlFor="mrpPack" className="block text-sm font-medium text-gray-700 mb-1">
                    MRP is for how many units
                  </label>
                  <input
                    id="mrpPack"
                    name="mrpPack"
                    type="number"
                    step="any" min="0" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                    placeholder="1 (10 for a strip of 10 tablets)"
                  />
                </div>
                
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Tax Type
                  </label>
                  <select name="taxType" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500">
                    <option value="">Select</option>
                    <option value="Exclusive">Exclusive</option>
                    <option value="Inclusive">Inclusive</option>
                  </select>
                </div>
                
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Tax
                  </label>
                  <input
                    name="tax"
                    type="number"
                    min="0"
                    max="100"
                    step="0.01"
                    placeholder="Tax rate in %, e.g. 18"
                    className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  />
                </div>
                <div>
                  <label htmlFor="hsnCode" className="block text-sm font-medium text-gray-700 mb-1">
                    HSN code
                  </label>
                  <input
                    id="hsnCode"
                    name="hsnCode"
                    type="text"
                    inputMode="numeric"
                    maxLength={8}
                    pattern="[0-9]{2,8}"
                    title="2 to 8 digits, such as 0902 or 61091000."
                    autoComplete="off"
                    placeholder="2 to 8 digits, e.g. 0902"
                    aria-describedby="hsnHint"
                    className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  />
                  <p id="hsnHint" className="mt-1 text-xs text-gray-500">Optional. Printed on GST invoices and used in the HSN summary of GST returns.</p>
                </div>
                
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Discount Type
                  </label>
                  <select
                    name="discountType"
                    className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                    value={discountType}
                    onChange={(e) => {
                      setDiscountType(e.target.value);
                      if (!e.target.value) {
                        const v = e.target.form?.elements.namedItem('discountValue');
                        if (v) v.value = '';
                      }
                    }}
                  >
                    <option value="">None</option>
                    <option value="Percentage">Percentage</option>
                    <option value="Fixed">Fixed</option>
                  </select>
                </div>
                
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Discount Value
                  </label>
                  <input
                    name="discountValue"
                    type="number"
                    step="0.01" min="0"
                    max={discountType === 'Percentage' ? 100 : undefined}
                    disabled={!discountType}
                    required={!!discountType}
                    className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500 disabled:bg-gray-100 disabled:text-gray-500"
                    placeholder={discountType === 'Percentage' ? 'Percent off, 0 to 100' : discountType === 'Fixed' ? 'Amount off' : 'No discount'}
                  />
                </div>
                
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Quantity Alert
                  </label>
                  <input 
                    name="quantityAlert"
                    type="number" 
                    
                    step={qtyStep(allowFraction)} min="0" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                    placeholder="Enter alert quantity"
                  />
                </div>
              </div>
            ) : (
              <div>
                <div className="mb-6">
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Variant Attribute
                  </label>
                  {/* Fills the Variation column of both rows below. */}
                  <select
                    aria-label="Variant attribute"
                    defaultValue=""
                    onChange={(e) => {
                      setVariantAttr(e.target.value);
                      for (let i = 1; i <= variantRows.length; i++) {
                        const input = e.target.form?.elements.namedItem(`variantAttribute${i}`);
                        if (input) input.value = e.target.value;
                      }
                    }}
                    className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  >
                    <option value="">Choose</option>
                    <option value="Color">Color</option>
                    <option value="Size">Size</option>
                    <option value="Material">Material</option>
                  </select>
                </div>
                
                {/* Rows become cards where the table does not fit (index.css). The
                    inputs are found by name, so each is on the page once. */}
                <div className="pos-table-wrap variant-rows">
                  <table className="pos-table">
                    <thead>
                      <tr>
                        <th>Variation</th>
                        <th>Variant value</th>
                        <th>SKU</th>
                        <th>Quantity</th>
                        <th>Purchase price</th>
                        <th>Price</th>
                        <th>MRP</th>
                        <th>Actions</th>
                      </tr>
                    </thead>
                    <tbody>
                      {variantRows.map((row, idx) => {
                        const n = idx + 1;
                        const example = ['Red', 'Blue'][idx];
                        return (
                          <tr key={row.id}>
                            <td data-label="Variation">
                              <input name={`variantAttribute${n}`}
                                type="text"
                                aria-label={`Variation, row ${n}`}
                                defaultValue={variantAttr}
                                className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                                placeholder="Color"
                              />
                            </td>
                            <td data-label="Variant value">
                              <input name={`variantValue${n}`}
                                type="text"
                                aria-label={`Variant value, row ${n}`}
                                className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                                placeholder={example || 'Value'}
                              />
                            </td>
                            <td data-label="SKU" className="variant-wide">
                              <input name={`variantSKU${n}`}
                                type="text"
                                aria-label={`SKU, row ${n}`}
                                className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                                placeholder={example ? `FD001-${example.toUpperCase()}` : 'SKU'}
                              />
                            </td>
                            <td data-label="Quantity" className="variant-wide">
                              <div className="flex items-center">
                                <button type="button" className="px-2 py-1 bg-gray-200 rounded-l" aria-hidden="true" tabIndex={-1} onClick={(e) => bumpQty(e, -1)}>-</button>
                                <input name={`variantQuantity${n}`}
                                  type="number" step={qtyStep(allowFraction)} min="0"
                                  aria-label={`Quantity, row ${n}`}
                                  className="w-16 px-2 py-1 border-y border-gray-600 text-center"
                                  placeholder={['10', '15'][idx] || '0'}
                                />
                                <button type="button" className="px-2 py-1 bg-gray-200 rounded-r" aria-hidden="true" tabIndex={-1} onClick={(e) => bumpQty(e, 1)}>+</button>
                              </div>
                            </td>
                            <td data-label="Purchase price">
                              <input name={`variantCost${n}`}
                                type="number"
                                step="0.01" min="0"
                                aria-label={`Purchase price, row ${n}`}
                                className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                                placeholder="Optional"
                              />
                            </td>
                            <td data-label="Price">
                              <input name={`variantPrice${n}`}
                                type="number"
                                step="0.01" min="0"
                                aria-label={`Price, row ${n}`}
                                className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                                placeholder="7.99"
                              />
                            </td>
                            <td data-label="MRP" className="variant-wide">
                              <input name={`variantMrp${n}`}
                                type="number"
                                step="0.01" min="0"
                                aria-label={`MRP, row ${n}`}
                                className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                                placeholder="Optional"
                                aria-describedby={`variantMrpWarn${n}`}
                              />
                              {mrpWarn[n] && <p id={`variantMrpWarn${n}`} className="mt-1 text-xs text-danger">{mrpWarn[n]}</p>}
                            </td>
                            <td data-label={`Variant ${n}`} className="variant-actions">
                              <div className="flex gap-2">
                                <button
                                  type="button"
                                  className="p-1 text-black hover:bg-blue-50 rounded"
                                  aria-label={`Add a variant row after row ${n}`}
                                  title="Add a row below"
                                  onClick={() => addVariantRow(row.id)}
                                >
                                  <PlusCircleIcon className="w-5 h-5" />
                                </button>
                                <button
                                  type="button"
                                  className="p-1 text-red-600 hover:bg-red-50 rounded disabled:opacity-40 disabled:hover:bg-transparent"
                                  aria-label={`Remove row ${n}`}
                                  title={variantRows.length > 1 ? 'Remove this row' : 'At least one row is needed'}
                                  disabled={variantRows.length <= 1}
                                  onClick={() => removeVariantRow(row.id)}
                                >
                                  <XMarkIcon className="w-5 h-5" />
                                </button>
                              </div>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
                <button
                  type="button"
                  onClick={() => addVariantRow(null)}
                  className="mt-3 flex items-center text-sm font-medium text-black"
                >
                  <PlusCircleIcon className="w-4 h-4 mr-1" aria-hidden="true" />
                  Add variant
                </button>
              </div>
            )}
          </div>

          <div data-step="2" className={stepClass(currentStep, 2)}>
            <div className="mb-4">
              <label htmlFor="productImage" className="block text-sm font-medium text-gray-700 mb-2">
                Product picture
              </label>
              <label className="flex flex-col items-center justify-center w-full h-32 border-2 border-dashed border-gray-600 rounded-lg cursor-pointer hover:bg-gray-50">
                <div className="flex flex-col items-center justify-center pt-5 pb-6">
                  <PlusCircleIcon className="w-8 h-8 text-gray-400" />
                  <p className="text-sm text-gray-500 mt-2">
                    <span className="font-semibold">{imageBusy ? 'Preparing the photo…' : selectedImages.length ? 'Choose another picture' : 'Click to choose a picture'}</span>
                  </p>
                  <p className="text-xs text-gray-500">{PHOTO_RULES_TEXT}</p>
                </div>
                <input
                  id="productImage"
                  type="file"
                  className="sr-only"
                  accept={IMAGE_ACCEPT}
                  disabled={imageBusy}
                  aria-invalid={!!imageError}
                  aria-describedby={imageError ? 'productImageError' : undefined}
                  onChange={handleImageUpload}
                />
              </label>
              {imageError && (
                <p id="productImageError" role="alert" className="mt-2 text-sm text-danger">
                  {imageError}
                </p>
              )}
            </div>
            
            {selectedImages.length > 0 && (
              <div className="mt-6">
                <h3 className="text-sm font-medium text-gray-700 mb-3">Selected picture</h3>
                <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-4">
                  {selectedImages.map((img, index) => (
                    <div key={index} className="relative group">
                      <img 
                        src={img} 
                        alt={`Product preview ${index}`} 
                        className="w-full h-32 object-cover rounded-lg border border-gray-600"
                      />
                      <button 
                        type="button"
                        aria-label="Remove picture"
                        className="absolute top-1 right-1 p-1 bg-red-500 text-white rounded-full"
                        onClick={() => removeImage(index)}
                      >
                        <XMarkIcon className="w-4 h-4" />
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>

          <div data-step="3" className={stepClass(currentStep, 3)}>
            <div className="p-3 bg-gray-50 rounded-lg border border-gray-600 mb-6">
              <div className="flex flex-wrap gap-4">
                <label className="flex items-center">
                  <input name="warranties"
                    type="checkbox" 
                    className="h-4 w-4 text-blue-600 focus:ring-blue-500 rounded"
                    checked={customFields.warranties}
                    onChange={() => toggleCustomField('warranties')}
                  />
                  <span className="ml-2 text-gray-700">Warranties</span>
                </label>
                <label className="flex items-center">
                  <input name="manufacturer"
                    type="checkbox" 
                    className="h-4 w-4 text-blue-600 focus:ring-blue-500 rounded"
                    checked={customFields.manufacturer}
                    onChange={() => toggleCustomField('manufacturer')}
                  />
                  <span className="ml-2 text-gray-700">Manufacturer</span>
                </label>
                <label className="flex items-center">
                  <input name="expiry"
                    type="checkbox" 
                    className="h-4 w-4 text-blue-600 focus:ring-blue-500 rounded"
                    checked={customFields.expiry}
                    onChange={() => toggleCustomField('expiry')}
                  />
                  <span className="ml-2 text-gray-700">Expiry</span>
                </label>
              </div>
            </div>
            
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              {customFields.warranties && (
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Warranty
                  </label>
                  <select name="warranty" className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500">
                    <option value="">Select</option>
                    <option value="1 Year Warranty">1 Year Warranty</option>
                    <option value="2 Year Warranty">2 Year Warranty</option>
                    <option value="Lifetime Warranty">Lifetime Warranty</option>
                  </select>
                </div>
              )}
              
              {customFields.manufacturer && (
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Manufacturer
                  </label>
                  <input name="manufacturerName"
                    type="text" 
                    className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                    placeholder="Enter manufacturer"
                  />
                </div>
              )}
              
              {customFields.manufacturer && (
                <div>
                  <label htmlFor="manufacturedDate" className="block text-sm font-medium text-gray-700 mb-1">
                    Manufactured Date
                  </label>
                  <input
                    id="manufacturedDate"
                    name="manufacturedDate"
                    type="date"
                    max={today}
                    value={dates.manufacturedDate}
                    onChange={(e) => setDates((d) => ({ ...d, manufacturedDate: e.target.value }))}
                    aria-invalid={!!dateErr.manufacturedDate}
                    aria-describedby={dateErr.manufacturedDate ? 'manufacturedDateError' : undefined}
                    className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500 aria-[invalid=true]:border-danger"
                  />
                  {dateErr.manufacturedDate && (
                    <p id="manufacturedDateError" className="mt-1 text-xs text-danger">{dateErr.manufacturedDate}</p>
                  )}
                </div>
              )}
              
              {customFields.expiry && (
                <div>
                  <label htmlFor="expiryDate" className="block text-sm font-medium text-gray-700 mb-1">
                    Expiry Date
                  </label>
                  <input
                    id="expiryDate"
                    name="expiryDate"
                    type="date"
                    min={laterOf(today, customFields.manufacturer ? nextDay(dates.manufacturedDate) : '')}
                    value={dates.expiryDate}
                    onChange={(e) => setDates((d) => ({ ...d, expiryDate: e.target.value }))}
                    aria-invalid={!!dateErr.expiryDate}
                    aria-describedby={dateErr.expiryDate ? 'expiryDateError' : 'expiryDateHint'}
                    className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500 aria-[invalid=true]:border-danger"
                  />
                  {dateErr.expiryDate ? (
                    <p id="expiryDateError" className="mt-1 text-xs text-danger">{dateErr.expiryDate}</p>
                  ) : (
                    <p id="expiryDateHint" className="mt-1 text-xs text-gray-500">After the manufacturing date, and not already passed.</p>
                  )}
                </div>
              )}
            </div>
          </div>
          </FormBody>

        <FormFooter 
          cancelPath="/products" 
          submitLabel="Add Product" 
          disabled={imageBusy || !hasPermission('products', 'create')}
          showStepNav
          currentStep={currentStep}
          totalSteps={4}
          onBack={goBack}
          onNext={goNext}
        />
        </FormCard>
      </form>
      <StoreModal 
        showModal={showStoreModal}
        setShowModal={setShowStoreModal}
        onStoreCreated={handleStoreCreated}
      />

      {/* Outside the <form>: see QuickAddDialog. */}
      {quickAdd && (
        <QuickAddDialog
          config={quickConfigs[quickAdd]}
          open
          onOpenChange={(o) => !o && setQuickAdd(null)}
          initial={quickAdd === 'subcategory' && categoryId ? { categoryId: String(categoryId) } : undefined}
          onCreated={created[quickAdd]}
        />
      )}
      {showSupplierModal && (
        <QuickAddDialog
          config={supplierConfig}
          open
          onOpenChange={(o) => !o && setShowSupplierModal(false)}
          onCreated={handleSupplierCreated}
        />
      )}
    </FormPageLayout>
  );
};

export default AddProduct;
