import { Banknote, BookUser, CreditCard, Gift, Landmark, QrCode, ScrollText, Smartphone, Star, Wallet } from 'lucide-react';

// The pictures of payment methods by the key the server stores (icon).
export const METHOD_ICONS = {
  cash: { label: 'Cash', icon: Banknote },
  upi: { label: 'Phone', icon: Smartphone },
  card: { label: 'Card', icon: CreditCard },
  credit: { label: 'Customer account', icon: BookUser },
  cheque: { label: 'Cheque', icon: ScrollText },
  bank: { label: 'Bank', icon: Landmark },
  points: { label: 'Star', icon: Star },
  wallet: { label: 'Wallet', icon: Wallet },
  qr: { label: 'QR code', icon: QrCode },
  gift: { label: 'Gift', icon: Gift },
};

export const methodIcon = (key) => (METHOD_ICONS[key] || METHOD_ICONS.wallet).icon;
