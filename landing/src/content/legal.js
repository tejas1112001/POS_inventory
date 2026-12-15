// Words of the Terms & Conditions (/terms) and Privacy Policy (/privacy).
// They describe what MintoBill does today: check them when billing rules
// (docs/BILLING_DESIGN.md), data retention (docs/OPERATIONS.md) or the
// outside services we use change, and then change `updated` too.

export const updated = '15 December 2026';

export const terms = {
  title: 'Terms & Conditions',
  lead: 'The rules for using MintoBill, in plain words. By using MintoBill, you agree to these terms.',
  sections: [
    {
      id: 'about',
      title: 'About MintoBill',
      text: [
        'MintoBill is online billing, stock and point of sale (POS) software for shops in India. It is run from Pune, Maharashtra. In these terms, "we" means MintoBill and "you" means the business that uses it, including its staff.',
        'You must be at least 18 years old and allowed to act for your business.',
      ],
    },
    {
      id: 'account',
      title: 'Your account',
      list: [
        'We set up your shop and its web address after you contact us.',
        'Give us correct business details and keep them up to date.',
        'Keep your passwords safe. You are responsible for what your staff do with their logins.',
        'Tell us at once if you think someone else has used your account.',
      ],
    },
    {
      id: 'plans',
      title: 'Free trial, plans and payment',
      list: [
        'New shops usually start with a 14-day free trial. No card is needed for it.',
        'Paid plans are billed in advance, monthly or yearly. Our Pricing page shows what each plan costs and includes. The price shown is the final amount you pay, with no extra charges added at payment. For a Custom plan, we agree the final price with you first.',
        'If you set up automatic payment, your plan renews at the end of each period until you cancel. Online payments are handled by Razorpay.',
        'If we change the price of your plan, we tell you before your next renewal.',
      ],
    },
    {
      id: 'late',
      title: 'If a payment is missed',
      list: [
        'When a trial ends without a paid plan, your shop becomes read-only. You can see your data but cannot make new bills.',
        'When a renewal payment fails, you have 7 days to pay. After that, we may suspend your shop until the payment is made.',
        'A shop that stays unpaid for 30 days after it becomes read-only or suspended is closed. Its data can be deleted once 90 days have passed. We email you before we delete anything.',
      ],
    },
    {
      id: 'cancel',
      title: 'Cancellation and refunds',
      list: [
        'You can cancel at any time by contacting us. You keep full access until your paid subscription expires, and we do not charge you again.',
        'You can ask for a refund within 7 days of a payment. Write to us from your registered email with your shop name and the reason.',
        'We review every request and reply by email. An approved refund goes back to the payment method you used.',
        'If you were charged twice or by mistake, tell us at any time and we will refund the wrong amount. Nothing here limits a refund that the law gives you.',
      ],
    },
    {
      id: 'your-duties',
      title: 'Your bills, taxes and records',
      text: [
        'MintoBill works out GST from the details you enter, such as your GSTIN, HSN codes, tax rates and prices. You are responsible for checking these details, for your bills and GST returns, and for any licence your business needs. MintoBill does not give tax or legal advice.',
        'MintoBill records how your customers pay you. It does not collect that money for you.',
      ],
    },
    {
      id: 'fair-use',
      title: 'Fair use',
      text: ['You must not:'],
      list: [
        'use MintoBill for anything illegal, or to make false bills',
        'send marketing emails to people who have not agreed to get them',
        "try to enter another shop's account, or harm or overload the service",
        'copy, resell or rent out MintoBill without our written permission',
      ],
    },
    {
      id: 'data',
      title: 'Your data and our software',
      text: [
        'The data you enter belongs to you. We use it only to run, support and protect the service, as our Privacy Policy explains. You can download your reports while your shop is open.',
        'The MintoBill software, name and logo belong to us. Your plan lets you use them only while your account is open.',
      ],
    },
    {
      id: 'service',
      title: 'Service and liability',
      text: [
        'We work to keep MintoBill running and your data safe, but we cannot promise that it will never stop or have an error. Internet, power and outside services can also fail.',
        'As far as the law allows, we are not responsible for indirect losses such as lost profit or lost sales. Our total liability is limited to the amount you paid us in the 12 months before the problem. Nothing in these terms removes a right that the law gives you.',
      ],
    },
    {
      id: 'closing',
      title: 'Suspension, changes and law',
      list: [
        'We may suspend or close an account that breaks these terms. When we can, we warn you first.',
        'We may update these terms. We change the date on this page and tell you about important changes by email or in the app.',
        'The laws of India apply to these terms. The courts in Pune, Maharashtra will decide any dispute that we cannot settle together.',
      ],
    },
  ],
  contactText: 'Questions about these terms? Write to us or call us.',
  other: { to: '/privacy', label: 'Read our Privacy Policy' },
};

export const privacy = {
  title: 'Privacy Policy',
  lead: 'What information MintoBill collects, why we need it, and the choices you have.',
  sections: [
    {
      id: 'who',
      title: 'Who this policy covers',
      text: [
        'This policy covers visitors to our website, shops that use MintoBill and their staff, and our marketing partners. We handle personal data under the laws of India, including the Digital Personal Data Protection Act, 2023.',
        "Shops also use MintoBill to keep details of their own customers and suppliers. The shop decides what to collect and why, and we handle that data only on the shop's behalf. If you are a customer of a shop, please contact the shop first.",
      ],
    },
    {
      id: 'collect',
      title: 'What we collect',
      list: [
        'Demo requests and questions: your name, phone number, email, business details and message.',
        'Shop accounts: business name, address, GSTIN, and the names, emails and roles of the owner and staff.',
        'Shop records: products, stock, bills, payments, and customer and supplier details entered by the shop.',
        'Subscription payments: your plan, amounts, dates and payment status. Razorpay collects your card, UPI or bank details. We do not store them.',
        'Partners: the details in your application, the shops you refer, and your commissions and payouts.',
        'Technical records: IP address, sign-in times and important actions, used for security and to fix problems.',
      ],
    },
    {
      id: 'use',
      title: 'How we use it',
      list: [
        'to set up and run your shop, and to give you support',
        'to take payment for your plan and keep our accounts',
        'to send service emails, such as receipts, password resets and payment reminders',
        'to answer your requests and run the partner program',
        'to prevent misuse and to follow the law',
      ],
      after: ['We do not sell personal data, and we do not show you adverts from other companies.'],
    },
    {
      id: 'cookies',
      title: 'Cookies',
      text: [
        'We use cookies only to keep you signed in. Your browser may also store small settings, such as your receipt paper size, or the code of the partner who referred you (used for 30 days). We do not use advertising or tracking cookies.',
      ],
    },
    {
      id: 'share',
      title: 'Who we share it with',
      text: ['We share only what is needed, with:'],
      list: [
        'Razorpay, for subscription payments',
        'our hosting, email (Google) and alert (ntfy) providers, which help us run the service',
        'the partner who referred your shop, who can see the progress of that referral',
        'government bodies or courts, when the law requires it',
      ],
      after: [
        'Some of these providers may handle data outside India. A shop can also choose its own email provider to send its bills and emails.',
      ],
    },
    {
      id: 'safe',
      title: 'How we protect it',
      text: [
        "Data is encrypted while it travels between your browser and our servers. Each shop has its own separate data space, passwords are stored in a form that nobody can read, and staff see only what their role allows. If our support team needs to open your shop to help you, that access is recorded.",
        'No system is completely safe. If a data breach affects you, we will inform you and the authorities as the law requires.',
      ],
    },
    {
      id: 'keep',
      title: 'How long we keep it',
      list: [
        'Shop data: while your account is open. After a shop closes for non-payment, its data can be deleted once 90 days have passed since it became read-only or suspended.',
        'Final copy: we keep one last copy of a deleted shop for up to 1 year, in case it is needed for a legal or recovery reason.',
        'Payment and tax records: as long as the law requires.',
        'Demo requests and partner details: as long as we need them for the request or the partner program.',
      ],
    },
    {
      id: 'rights',
      title: 'Your rights',
      text: [
        'You can ask us to show, correct or delete your personal data, or withdraw your consent. Write to us from your registered email so we can confirm that it is you. We may need to keep some records when the law requires it.',
        'To stop marketing emails from a shop, use the unsubscribe link in the email.',
      ],
    },
    {
      id: 'changes',
      title: 'Changes to this policy',
      text: [
        'MintoBill is made for businesses and is not meant for anyone under 18. We may update this policy. We change the date on this page and tell you about important changes by email or in the app.',
      ],
    },
  ],
  contactText: 'For a privacy question, request or complaint, write to us or call us. If you are not happy with our answer, you can complain to the Data Protection Board of India.',
  other: { to: '/terms', label: 'Read our Terms & Conditions' },
};
