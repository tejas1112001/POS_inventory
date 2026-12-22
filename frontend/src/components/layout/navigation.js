// The staff app's menu (docs/UI_REDESIGN_PLAN.md §4.2). Each item names the
// permission that shows it; a group with no visible item is hidden. These
// only decide what is shown: the server checks every action itself.
import {
  BarChart3,
  Boxes,
  CalendarClock,
  Trash2,
  ClipboardCheck,
  CreditCard,
  FileText,
  Globe,
  LayoutDashboard,
  Mail,
  Package,
  ReceiptText,
  RotateCcw,
  Ruler,
  Shirt,
  Settings,
  ShieldCheck,
  ShoppingCart,
  SlidersHorizontal,
  Award,
  Tag,
  Truck,
  UserCog,
  Users,
  Building2,
  Store,
} from 'lucide-react';

export const REPORT_PATHS = ['/reports', '/sales-report', '/purchase-report', '/customer-report', '/customer-due-report', '/reports/expiry', '/reports/gst', '/reports/profit'];

export const NAV = [
  { title: 'Overview', items: [{ label: 'Dashboard', path: '/dashboard', icon: LayoutDashboard, perm: ['dashboard', 'view'] }] },
  {
    title: 'Sell',
    items: [
      { label: 'Checkout', path: '/pos', icon: ShoppingCart, perm: ['pos', 'view'] },
      { label: 'Orders', path: '/sales', icon: ReceiptText, perm: ['sales', 'view'], also: ['/add-sale'] },
      { label: 'Returns', path: '/sales-return', icon: RotateCcw, perm: ['sales_returns', 'view'], also: ['/add-sales-return'] },
      { label: 'Invoices & dues', path: '/invoices', icon: FileText, perm: ['invoices', 'view'] },
    ],
  },
  {
    title: 'Inventory',
    items: [
      { label: 'Products', path: '/products', icon: Package, perm: ['products', 'view'], also: ['/add-product'] },
      { label: 'Stock', path: '/inventory', icon: Boxes, perm: ['inventory', 'view'] },
      { label: 'Adjustments & history', path: '/stock-adjustments', icon: SlidersHorizontal, perm: ['stock_adjustments', 'view'] },
      { label: 'Stock counts', path: '/stock-counts', icon: ClipboardCheck, perm: ['stock_counts', 'view'], module: 'stock_counts' },
      { label: 'Batches & expiry', path: '/batches', icon: CalendarClock, perm: ['batches', 'view'], module: 'batch_expiry' },
      { label: 'Write-offs', path: '/write-offs', icon: Trash2, perm: ['batches', 'view'], module: 'batch_expiry' },
      { label: 'Purchases', path: '/purchases', icon: Truck, perm: ['purchases', 'view'], also: ['/add-purchase'] },
    ],
  },
  {
    title: 'Contacts',
    items: [
      { label: 'Customers', path: '/customers', icon: Users, perm: ['customers', 'view'], also: ['/add-customer'] },
      { label: 'Suppliers', path: '/suppliers', icon: Building2, perm: ['suppliers', 'view'], also: ['/add-supplier'] },
      { label: 'Email campaigns', path: '/campaigns', icon: Mail, perm: ['campaigns', 'view'] },
    ],
  },
  {
    title: 'Catalogue setup',
    items: [
      { label: 'Categories', path: '/categories', icon: Tag, perm: ['categories', 'view'], also: ['/add-category'] },
      { label: 'Brands', path: '/brands', icon: Award, perm: ['brands', 'view'], also: ['/add-brand'] },
      { label: 'Units', path: '/units', icon: Ruler, perm: ['units', 'view'], also: ['/add-unit'] },
      { label: 'Attributes', path: '/attributes', icon: Shirt, perm: ['attributes', 'view'], module: 'product_attributes' },
    ],
  },
  { title: 'Reports', items: [{ label: 'Reports', path: '/sales-report', icon: BarChart3, perm: ['reports', 'view'], also: REPORT_PATHS }] },
  { title: 'Online shop', items: [{ label: 'Storefront', path: '/showcase-settings', icon: Globe, perm: ['stores', 'edit'] }] },
  {
    title: 'Team',
    items: [
      { label: 'Users', path: '/users', icon: UserCog, perm: ['users', 'view'], also: ['/billers'] },
      { label: 'Roles & permissions', path: '/roles', icon: ShieldCheck, perm: ['roles', 'view'], also: ['/add-role', '/edit-role'] },
    ],
  },
  {
    title: 'Settings',
    items: [
      { label: 'Settings', path: '/settings', icon: Settings, perm: null },
      { label: 'Stores', path: '/stores', icon: Store, perm: ['stores', 'view'] },
      { label: 'Plan & billing', path: '/billing', icon: CreditCard, perm: ['billing', 'view'] },
    ],
  },
];

// visibleNav keeps the items the user may open and drops empty groups. An
// item with a module (industry P1) also needs that module switched on for
// the shop; hasModule defaults to "on" for callers that do not pass it.
export function visibleNav(hasPermission, hasModule = () => true) {
  return NAV.map((g) => ({
    ...g,
    items: g.items.filter((i) => (!i.perm || hasPermission(i.perm[0], i.perm[1])) && (!i.module || hasModule(i.module))),
  })).filter((g) => g.items.length > 0);
}

// isItemActive: the item's page or one of its sub-pages is open.
export function isItemActive(item, pathname) {
  return [item.path, ...(item.also || [])].some((p) => pathname === p || pathname.startsWith(`${p}/`));
}

// Page titles for the top bar (new names; old addresses keep working).
export const TITLES = {
  '/dashboard': 'Dashboard',
  '/pos': 'Checkout',
  '/sales': 'Orders',
  '/add-sale': 'New order',
  '/sales-return': 'Returns',
  '/add-sales-return': 'New return',
  '/invoices': 'Invoices & dues',
  '/products': 'Products',
  '/products/above-mrp': 'Prices above MRP',
  '/add-product': 'Add product',
  '/inventory': 'Stock',
  '/stock-adjustments': 'Adjustments & history',
  '/stock-counts': 'Stock counts',
  '/batches': 'Batches & expiry',
  '/write-offs': 'Write-offs',
  '/reports/expiry': 'Reports',
  '/reports/gst': 'Reports',
  '/reports/profit': 'Reports',
  '/purchases': 'Purchases',
  '/add-purchase': 'New purchase',
  '/categories': 'Categories',
  '/add-category': 'Add category',
  '/brands': 'Brands',
  '/add-brand': 'Add brand',
  '/units': 'Units',
  '/add-unit': 'Add unit',
  '/suppliers': 'Suppliers',
  '/add-supplier': 'Add supplier',
  '/customers': 'Customers',
  '/campaigns': 'Email campaigns',
  '/add-customer': 'Add customer',
  '/users': 'Users',
  '/billers': 'Users',
  '/roles': 'Roles & permissions',
  '/add-role': 'New role',
  '/edit-role': 'Edit role',
  '/reports': 'Reports',
  '/sales-report': 'Reports',
  '/purchase-report': 'Reports',
  '/customer-report': 'Reports',
  '/customer-due-report': 'Reports',
  '/showcase-settings': 'Storefront',
  '/settings': 'Settings',
  '/stores': 'Stores',
  '/billing': 'Plan & billing',
};

export function pageTitle(pathname) {
  if (TITLES[pathname]) return TITLES[pathname];
  const match = Object.keys(TITLES).find((p) => pathname.startsWith(`${p}/`));
  return match ? TITLES[match] : '';
}
