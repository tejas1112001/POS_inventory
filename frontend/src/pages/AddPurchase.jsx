import { toast } from '../../shared/toast/store';
import React, { useState, useEffect } from 'react';
import FormFooter from '../components/forms/FormFooter';
import FormPageLayout, { FormCard, FormBody } from '../components/forms/FormPageLayout';
import FormStepper from '../components/forms/FormStepper';
import { useFormWizard, FORM_STEPS } from '../hooks/useFormWizard';
import { useNavigate } from 'react-router-dom';
import QuickAddDialog from '../components/forms/QuickAddDialog';
import { supplierConfig } from './recordConfigs';
import { api } from '../services/api';
import { todayInShop } from '@/lib/format';
import { beep, findByCode } from '@/lib/scan';
import { useScanner } from '@/hooks/useScanner';
import { usePermission } from '../hooks/usePermission';
import { formatCurrency } from '@/lib/format';
import { addQty, fmtQty, roundQty } from '@/lib/qty';
import { purchaseUnitsOf, unitOptionLabel } from '@/lib/saleUnits';
import {
  InformationCircleIcon,
  PlusCircleIcon,
  XMarkIcon
} from '@heroicons/react/24/outline';

const AddPurchase = () => {
  const [suppliers, setSuppliers] = useState([]);
  const [products, setProducts] = useState([]);
  const [stores, setStores] = useState([]);
  const [showSupplierModal, setShowSupplierModal] = useState(false);
  // The chosen supplier; one added with "+ Add New" is selected.
  const [supplierId, setSupplierId] = useState('');
  const [purchaseItems, setPurchaseItems] = useState([]);
  const { currentStep, goNext, goBack, goToStep } = useFormWizard(2);
  const { hasPermission } = usePermission();
  
  const navigate = useNavigate();

  useEffect(() => {
    fetchOptions();
  }, []);

  const fetchOptions = async () => {
  try {
    const [suppliersResponse, productsResponse, storesResponse] = await Promise.all([
      api.get('/api/suppliers'),
      api.get('/api/products'), 
      api.get('/api/stores')
    ]);
    setSuppliers(suppliersResponse);
    setProducts(productsResponse);
    setStores(storesResponse);
  } catch (error) {
    console.error('Error fetching options:', error);
  }
};
  const handleSupplierCreated = (newSupplier) => {
    setSuppliers(prevSuppliers => [...prevSuppliers, newSupplier]);
    setSupplierId(String(newSupplier.id));
  };
  const handleSubmit = async (e) => {
    e.preventDefault();
    
    try {
      const formData = new FormData(e.target);
      const data = Object.fromEntries(formData.entries());
      
      // Calculate totals from purchase items
      let subtotal = 0;
      const items = purchaseItems.map((item, index) => {
        const quantity = parseFloat(data[`quantity_${index}`]) || 0;
        const unitPrice = parseFloat(data[`unitPrice_${index}`]) || 0;
        const itemTotal = lineTotal({ ...item, quantity, unitPrice });
        subtotal += itemTotal;
        
        return {
          productId: item.productId,
          variantId: item.variantId,
          storeId: item.storeId,
          quantity: quantity, // in the line's unit (H3)
          unitPrice: unitPrice, // per base unit
          ...(item.unitId ? { unitId: Number(item.unitId) } : {}),
          subtotal: itemTotal
        };
      });

      const total = subtotal;
      const paid = parseFloat(data.paid) || 0;
      const due = total - paid;
      
      const purchaseData = {
        reference: data.reference,
        date: data.date || new Date().toISOString().split('T')[0],
        status: data.status || 'Pending',
        payment_status: data.payment_status || 'Unpaid',
        total: total,
        paid: paid,
        due: due,
        supplierId: data.supplierId,
        purchaseItems: items
      };
      
      await api.post('/api/purchases', purchaseData);
      toast.success('Purchase saved.');
      navigate('/purchases');
    } catch (error) {
      console.error('Error creating purchase:', error);
    }
  };

  const addPurchaseItem = () => {
    setPurchaseItems([...purchaseItems, { 
      productId: '', 
      variantId: '', 
      storeId: stores[0]?.id || '', 
      quantity: '1',
      unitPrice: '',
      unitId: ''
    }]);
  };

  const removePurchaseItem = (index) => {
    const newItems = [...purchaseItems];
    newItems.splice(index, 1);
    setPurchaseItems(newItems);
  };

  const updatePurchaseItem = (index, field, value) => {
    const newItems = [...purchaseItems];
    newItems[index] = { ...newItems[index], [field]: value };
    
    // If product changes, auto-select the first variant (and the base unit)
    if (field === 'productId') {
      newItems[index].unitId = '';
      const product = products.find(p => String(p.id) === String(value));
      if (product && product.ProductVariants && product.ProductVariants.length > 0) {
        newItems[index].variantId = product.ProductVariants[0].id;
      } else {
        newItems[index].variantId = '';
      }
    }
    
    setPurchaseItems(newItems);
  };

  // Barcode scanning on the Items step (industry P1 item 3): a scan adds
  // the variant with quantity 1, or one more on its existing line.
  useScanner(
    (code) => {
      const hit = findByCode(products, code);
      if (!hit) {
        beep();
        toast.error(`No product with barcode ${code}`);
        return;
      }
      setPurchaseItems((prev) => {
        const same = prev.find((i) => String(i.variantId) === String(hit.variant.id));
        if (same) return prev.map((i) => (i === same ? { ...i, quantity: String(addQty(i.quantity, 1)) } : i));
        // A case code (several barcodes) starts the line in its unit when the product is bought in it.
        const caseUnit = hit.unitId && purchaseUnitsOf(hit.product).some((u) => String(u.unitId) === String(hit.unitId)) ? String(hit.unitId) : '';
        const line = { productId: hit.product.id, variantId: hit.variant.id, storeId: stores[0]?.id || '', quantity: '1', unitPrice: hit.variant.cost != null ? String(hit.variant.cost) : '', unitId: caseUnit };
        const empty = prev.find((i) => !i.productId);
        return empty ? prev.map((i) => (i === empty ? { ...i, ...line, storeId: i.storeId || line.storeId } : i)) : [...prev, line];
      });
    },
    { enabled: currentStep === 1 }
  );

  const getProductVariants = (productId) => {
    const product = products.find(p => String(p.id) === String(productId));
    return product?.ProductVariants || [];
  };

  // H3: the units a line's product is bought in, and the chosen one.
  const productOf = (item) => products.find((p) => String(p.id) === String(item.productId));
  const lineUnit = (item) => (item.unitId ? purchaseUnitsOf(productOf(item)).find((u) => String(u.unitId) === String(item.unitId)) : null);
  const lineFactor = (item) => lineUnit(item)?.factor || 1;

  const calculateDueAmount = (e) => {
    const form = e.target.form;
    const total = parseFloat(form.total?.value) || 0;
    const paid = parseFloat(form.paid?.value) || 0;
    if (form.due) {
      form.due.value = (total - paid).toFixed(2);
    }
  };

  // Calculate total from purchase items
  // The quantity is in the line's unit, the price per base unit (H3).
  const lineTotal = (item) => roundQty((parseFloat(item.quantity) || 0) * lineFactor(item)) * (parseFloat(item.unitPrice) || 0);
  const calculateTotal = () => purchaseItems.reduce((total, item) => total + lineTotal(item), 0);

  // Update total when purchase items change
  useEffect(() => {
    const total = calculateTotal();
    const totalInput = document.querySelector('[name="total"]');
    const paidInput = document.querySelector('[name="paid"]');
    const dueInput = document.querySelector('[name="due"]');
    
    if (totalInput) totalInput.value = total.toFixed(2);
    if (dueInput && paidInput) {
      const paid = parseFloat(paidInput.value) || 0;
      dueInput.value = (total - paid).toFixed(2);
    }
  }, [purchaseItems]);

  return (
    <FormPageLayout>

      <form className="flex min-h-0 flex-1 flex-col" onSubmit={handleSubmit}>
        <FormCard>
          <FormBody>
            <FormStepper
              steps={FORM_STEPS.purchase}
              currentStep={currentStep}
              onStepClick={goToStep}
            />

          <div className={currentStep === 0 ? 'block' : 'hidden'}>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Reference <span className="text-red-500">*</span>
                </label>
                <input 
                  name="reference"
                  type="text" 
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  placeholder="Enter reference number"
                  required
                />
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Date <span className="text-red-500">*</span>
                </label>
                <input 
                  name="date"
                  type="date" 
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  required
                  defaultValue={todayInShop()}
                />
              </div>
              
              <div>
                <div className="flex items-center justify-between mb-1">
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Supplier <span className="text-red-500">*</span>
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
                  required
                >
                  <option value="">Select supplier</option>
                  {suppliers.map(supplier => (
                    <option key={supplier.id} value={supplier.id}>
                      {supplier.name}
                    </option>
                  ))}
                </select>
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Status <span className="text-red-500">*</span>
                </label>
                <select 
                  name="status" 
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  required
                >
                  {/* Received is final and moves stock in: it needs purchases:approve (C-09). */}
                  <option value="Pending">Pending</option>
                  <option value="Ordered">Ordered</option>
                  {hasPermission('purchases', 'approve') && <option value="Received">Received</option>}
                </select>
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Total Amount
                </label>
                <input 
                  name="total"
                  type="number" 
                  step="0.01"
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500 bg-gray-100"
                  placeholder="0.00"
                  readOnly
                />
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Paid Amount
                </label>
                <input 
                  name="paid"
                  type="number" 
                  step="0.01"
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  placeholder="0.00"
                  defaultValue="0"
                  onChange={calculateDueAmount}
                />
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Due Amount
                </label>
                <input 
                  name="due"
                  type="number" 
                  step="0.01"
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500 bg-gray-100"
                  placeholder="0.00"
                  readOnly
                />
              </div>
              
              <div>
                <label className="block text-sm font-medium text-gray-700 mb-1">
                  Payment Status <span className="text-red-500">*</span>
                </label>
                <select 
                  name="payment_status" 
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  required
                >
                  <option value="Unpaid">Unpaid</option>
                  <option value="Paid">Paid</option>
                  <option value="Overdue">Overdue</option>
                </select>
              </div>
            </div>
          </div>

          <div className={currentStep === 1 ? 'block' : 'hidden'}>
            <div className="mb-4">
              <button 
                type="button" 
                className="flex items-center text-black text-sm p-2 bg-gray-100 rounded-lg hover:bg-gray-200"
                onClick={addPurchaseItem}
              >
                <PlusCircleIcon className="w-4 h-4 mr-1" />
                Add Item
              </button>
            </div>
            
            {purchaseItems.length > 0 ? (
              <div className="pos-table-wrap">
                <table className="pos-table">
                  <thead>
                    <tr>
                      <th>Product</th>
                      <th>Variant</th>
                      <th>Store</th>
                      <th>Unit</th>
                      <th>Quantity</th>
                      <th>Price per base unit</th>
                      <th>Total</th>
                      <th>Actions</th>
                    </tr>
                  </thead>
                  <tbody>
                    {purchaseItems.map((item, index) => {
                      const variants = getProductVariants(item.productId);
                      const product = productOf(item);
                      const units = purchaseUnitsOf(product);
                      const unit = lineUnit(item);
                      const baseName = product?.unit || 'base unit';
                      return (
                        <tr key={index}>
                          <td className="px-4 py-3">
                            <select 
                              className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                              value={item.productId}
                              onChange={(e) => updatePurchaseItem(index, 'productId', e.target.value)}
                              required
                            >
                              <option value="">Select product</option>
                              {products.map(product => (
                                <option key={product.id} value={product.id}>
                                  {product.name}
                                </option>
                              ))}
                            </select>
                          </td>
                          
                          <td className="px-4 py-3">
                            <select 
                              className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                              value={item.variantId}
                              onChange={(e) => updatePurchaseItem(index, 'variantId', e.target.value)}
                              required
                              disabled={!item.productId || variants.length === 0}
                            >
                              <option value="">Select variant</option>
                              {variants.map(variant => (
                                <option key={variant.id} value={variant.id}>
                                  {variant.sku || `Variant ${variant.id}`} (${variant.price})
                                </option>
                              ))}
                            </select>
                            {variants.length === 0 && item.productId && (
                              <p className="text-xs text-red-500 mt-1">No variants available for this product</p>
                            )}
                          </td>
                          
                          <td className="px-4 py-3">
                            <select 
                              className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                              value={item.storeId}
                              onChange={(e) => updatePurchaseItem(index, 'storeId', e.target.value)}
                              required
                            >
                              {stores.map(store => (
                                <option key={store.id} value={store.id}>{store.name}</option>
                              ))}
                            </select>
                          </td>
                          
                          <td className="px-4 py-3">
                            {/* H3: buy in the base unit or one of the product's purchase units. */}
                            <select
                              aria-label={`Unit of line ${index + 1}`}
                              className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                              value={item.unitId || ''}
                              onChange={(e) => updatePurchaseItem(index, 'unitId', e.target.value)}
                              disabled={units.length === 0}
                            >
                              <option value="">{product?.unit || 'Base unit'}</option>
                              {units.map((u) => (
                                <option key={u.unitId} value={u.unitId}>{unitOptionLabel(u)}</option>
                              ))}
                            </select>
                          </td>

                          <td className="px-4 py-3">
                            <input 
                              name={`quantity_${index}`}
                              type="number" 
                              className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                              min="0"
                              step="any"
                              value={item.quantity}
                              onChange={(e) => updatePurchaseItem(index, 'quantity', e.target.value)}
                              required
                            />
                            {unit && (
                              <p className="mt-1 text-xs text-gray-500 tabular-nums">
                                = {fmtQty(roundQty((parseFloat(item.quantity) || 0) * unit.factor))} {baseName}
                              </p>
                            )}
                          </td>
                          
                          <td className="px-4 py-3">
                            <input 
                              name={`unitPrice_${index}`}
                              type="number" 
                              className="w-full px-2 py-1 border border-gray-600 rounded focus:ring-blue-500 focus:border-blue-500"
                              step="0.01"
                              min="0"
                              value={item.unitPrice}
                              onChange={(e) => updatePurchaseItem(index, 'unitPrice', e.target.value)}
                              required
                            />
                            {unit && item.unitPrice !== '' && (
                              <p className="mt-1 text-xs text-gray-500 tabular-nums">
                                per {baseName} · {formatCurrency((parseFloat(item.unitPrice) || 0) * unit.factor)} per {unit.name}
                              </p>
                            )}
                          </td>
                          
                          <td className="px-4 py-3">
                            <input 
                              type="text" 
                              className="w-full px-2 py-1 border border-gray-600 rounded bg-gray-100"
                              readOnly
                              value={lineTotal(item).toFixed(2)}
                            />
                          </td>
                          
                          <td className="px-4 py-3">
                            <button 
                              type="button" 
                              className="p-1 text-red-600 hover:bg-red-50 rounded"
                              onClick={() => removePurchaseItem(index)}
                            >
                              <XMarkIcon className="w-5 h-5" />
                            </button>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            ) : (
              <div className="text-center py-4 text-gray-500">
                No items added yet. Click "Add Item" to get started.
              </div>
            )}
          </div>
          </FormBody>

        <FormFooter 
          cancelPath="/purchases" 
          submitLabel="Add Purchase" 
          disabled={!hasPermission('purchases', 'create')}
          showStepNav
          currentStep={currentStep}
          totalSteps={2}
          onBack={goBack}
          onNext={goNext}
        />
        </FormCard>
      </form>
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

export default AddPurchase;
