// The payment popup (Razorpay Checkout). The server's security policy allows
// its script only on a page that was loaded as /billing, so a shop user who
// came to Billing from a menu link gets one reload first (Billing.jsx).
const SCRIPT = 'https://checkout.razorpay.com/v1/checkout.js';

let loading = null;

// loadRazorpay resolves to the Razorpay constructor.
export function loadRazorpay() {
  if (window.Razorpay) return Promise.resolve(window.Razorpay);
  if (!loading) {
    loading = new Promise((resolve, reject) => {
      const el = document.createElement('script');
      el.src = SCRIPT;
      el.onload = () => (window.Razorpay ? resolve(window.Razorpay) : reject(new Error('no Razorpay')));
      el.onerror = () => {
        el.remove();
        reject(new Error('script blocked'));
      };
      document.head.appendChild(el);
    }).finally(() => {
      loading = null;
    });
  }
  return loading;
}

// openPayment opens the popup and resolves to 'paid' when the popup says so
// (the server still checks with Razorpay) or 'closed' when it was closed.
export function openPayment(Razorpay, { keyId, subscriptionId, email, description, updateCard }) {
  return new Promise((resolve) => {
    const popup = new Razorpay({
      key: keyId,
      subscription_id: subscriptionId,
      // An overdue renewal: ask for another card and charge it to that one.
      ...(updateCard ? { subscription_card_change: true } : {}),
      name: 'MintoBill',
      description,
      prefill: { email },
      handler: () => resolve('paid'),
      modal: { ondismiss: () => resolve('closed'), confirm_close: true },
    });
    popup.open();
  });
}
