import QuickAddDialog from '@/components/forms/QuickAddDialog';
import { customerConfig } from '@/pages/recordConfigs';

// CustomerForm: "Add customer" at the checkout. The same fields and rules
// as the Customers page (phone required, a warning for a phone another
// customer has); onAddCustomer gets the saved customer.
export default function CustomerForm({ isOpen, onClose, onAddCustomer }) {
  if (!isOpen) return null;
  return <QuickAddDialog config={customerConfig} open onOpenChange={(o) => !o && onClose()} onCreated={onAddCustomer} />;
}
