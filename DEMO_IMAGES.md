# Veluno demo shop: images and prompts

Veluno is the demo shop that shows every part of the app. The seed tool builds it: `backend/tools/seed`, `-kind veluno`. (It was called Minto Mart from 2026-12-20 to 2026-12-24.)

This file lists the **53 pictures** the demo uses and gives a prompt to generate each one.

## How the pictures are used

- Put them in a `demo-images/` folder at the repo root, using the exact paths below.
- Run the seed with `-images ../demo-images` (see "Running the seed" at the end).
- A picture is attached **only when its record is created**. So generate the pictures **before** the seed runs on the live shop.
  - On a shop that already has the data, only the shop logo, store logos and banners are added later.
  - For anything else, add the picture by hand in the app.
- `go run ./tools/seed -list-images` prints the same list of paths.
- Do not commit `demo-images/`.

## File rules (the app refuses anything else)

| | |
|---|---|
| Format | PNG, JPG or WebP. No GIF, SVG or HEIC |
| Size | At most **2 MB** per file. Compress JPGs to about 85 % quality |
| Dimensions | At most 4096 px per side |
| Product, category, brand | Square, **1024 × 1024** |
| Logos | Square, **512 × 512** |
| Banners | Wide, **1920 × 640** (3 : 1) |
| File name | Exactly as listed. Lower case, hyphens. The `.png` ending can also be `.jpg`, `.jpeg` or `.webp` |

## Shared style (add to every prompt)

Use the same style for every picture so the shop looks like one brand.

**Products, categories:**
> Professional e-commerce product photo, single product centred, soft natural daylight from the left, warm off-white seamless background (#F5F1EA), gentle soft shadow, minimal Scandinavian styling, high detail, sharp focus, no text, no logos, no watermark, no people, square 1:1.

**Brands and logos:**
> Flat vector logo mark, simple and modern, centred on a plain background, generous empty margin, no mock-up, no extra text except the name given, square 1:1.

**Banners:**
> Wide lifestyle photograph, warm natural light, calm earthy palette (sage green, terracotta, oat, cream), plenty of empty space on the left for text, no text, no logos, no watermark, 3:1.

> **Brand names are made up.** Product pictures must show **plain, unbranded** packs and goods. Never show a real brand's logo or label.

---

## 1. Shop (4)

| File | Prompt |
|---|---|
| `shop/logo.png` | Logo for "Veluno", a calm lifestyle store. The word **Veluno** in a rounded modern serif, deep sage green (#3F5B4C) on cream (#F5F1EA), with a small leaf above the "V". *(Logo style.)* Shown on receipts and in the app. |
| `shop/store-logo.png` | The same Veluno mark: only the "V" with the leaf, inside a circle. Sage green on cream. *(Logo style.)* Online shop logo. |
| `shop/banner.png` | The inside of a bright boutique lifestyle store. Wooden shelves with glass jars of grains and dry fruits, folded linen shirts, ceramic mugs and soy candles, and potted plants. Large window light. *(Banner style.)* Koramangala store, online shop header. |
| `shop/branch-banner.png` | The corner of a cosy store with a coffee counter. Bags of coffee beans, a pour-over kettle, dark chocolate bars stacked on wood, and gift boxes tied with twine. Warm evening light. *(Banner style.)* Indiranagar store, online shop header. |

## 2. Categories (9)

| File | Prompt |
|---|---|
| `categories/gourmet-pantry.png` | Flat lay of glass jars of basmati rice, almonds, mixed dry fruits, rolled oats and jaggery on a linen cloth. *(Product style.)* |
| `categories/tea-coffee.png` | A ceramic cup of filter coffee next to loose tea leaves in a small bowl and a bag of coffee beans. *(Product style.)* |
| `categories/wellness-care.png` | An unlabelled amber glass bottle, a jar of gummies, a pump bottle of aloe gel and a bamboo toothbrush, arranged neatly. *(Product style.)* |
| `categories/men-s-fashion.png` | A neatly folded white linen shirt on khaki chinos, with a leather belt beside them. *(Product style.)* |
| `categories/women-s-fashion.png` | An indigo cotton kurta and a terracotta linen dress, folded and overlapping. *(Product style.)* |
| `categories/kids-fashion.png` | Two small folded kids' T-shirts, yellow and sky blue, with simple printed shapes. *(Product style.)* |
| `categories/footwear.png` | A pair of white canvas sneakers and a pair of tan leather sandals, side by side. *(Product style.)* |
| `categories/home-kitchen.png` | A lavender soy candle in an amber jar, a ceramic mug, a bamboo cutting board and a copper bottle. *(Product style.)* |
| `categories/accessories.png` | A canvas tote bag with a brown leather wallet and rolled cotton socks in front. *(Product style.)* |

## 3. Brands (6)

| File | Prompt |
|---|---|
| `brands/veluno-essentials.png` | Logo with the text "Veluno Essentials" under a simple sprig. Sage green on cream. *(Logo style.)* |
| `brands/terra-organics.png` | Logo with the text "Terra Organics" and a rounded earth and sprout mark. Terracotta on cream. *(Logo style.)* |
| `brands/pureleaf-wellness.png` | Logo with the text "PureLeaf Wellness" and a single clean leaf drawn in one line. Mint green on white. *(Logo style.)* |
| `brands/loomcraft.png` | Logo with the text "Loomcraft" and a woven-thread monogram "L". Indigo on off-white. *(Logo style.)* |
| `brands/strideon.png` | Logo with the text "StrideOn" and a dynamic shoe-sole swoosh shape. Charcoal and orange on white. *(Logo style.)* |
| `brands/hearth-co.png` | Logo with the text "Hearth & Co" and a small house with a flame inside. Warm brown on cream. *(Logo style.)* |

## 4. Products (34)

Every prompt below uses the **product style**. Products with sizes and colours have one picture, which shows the first colour.

### Gourmet Pantry

| File | Prompt |
|---|---|
| `products/organic-basmati-rice-loose.png` | A heap of long-grain basmati rice in a wooden scoop, with loose grains around it. |
| `products/mixed-dry-fruits-loose.png` | A wooden bowl of mixed almonds, cashews, raisins, pistachios and dried apricots. |
| `products/cold-pressed-groundnut-oil-1l.png` | A 1-litre clear glass bottle of golden groundnut oil with a cork stopper and a blank kraft label, with peanuts beside it. |
| `products/organic-jaggery-powder-500g.png` | A kraft paper stand-up pouch with a blank label, open to show golden-brown jaggery powder, with a small spoonful in front. |
| `products/premium-almonds-250g.png` | A clear resealable pouch of whole almonds with a blank cream label, with a few almonds spilled in front. |
| `products/rolled-oats-1kg.png` | A kraft paper bag of rolled oats with a blank label, and a small bowl of oats in front. |
| `products/70-dark-chocolate-100g.png` | A dark chocolate bar in plain matte cream paper wrapping, partly unwrapped to show the squares, with a broken piece beside it. |
| `products/wild-forest-honey-500g.png` | A 500 g glass jar of dark amber honey with a wooden dipper and a blank kraft label. |

### Tea & Coffee

| File | Prompt |
|---|---|
| `products/assam-gold-tea-250g.png` | A matte tin of loose black tea with the lid open, showing the dark leaves. Plain label. |
| `products/arabica-filter-coffee-500g.png` | A kraft coffee bag with a one-way valve and a blank label, and roasted coffee beans in front. |
| `products/cold-brew-coffee-can-250ml.png` | A slim 250 ml matte black drink can with no printing, cold and covered in condensation droplets. |
| `products/ginger-kombucha-330ml.png` | A 330 ml amber glass bottle of kombucha with a blank label, with slices of fresh ginger beside it. |

### Wellness & Care

| File | Prompt |
|---|---|
| `products/vitamin-c-1000mg-effervescent-20.png` | An unlabelled orange tube of effervescent tablets, with one tablet fizzing in a glass of water. |
| `products/multivitamin-gummies-30.png` | A white supplement jar with a blank label, with colourful gummy vitamins spilled in front. |
| `products/sunscreen-spf-50-50ml.png` | A 50 ml white squeeze tube of sunscreen with a blank label, and a small swirl of cream beside it. |
| `products/aloe-vera-gel-150ml.png` | A clear pump bottle of green aloe vera gel with a blank label, with a cut aloe leaf beside it. |
| `products/herbal-hand-wash-250ml.png` | An amber glass pump bottle of hand wash with a blank label, and a sprig of herbs beside it. |
| `products/bamboo-toothbrush-pack-of-2.png` | Two bamboo toothbrushes with charcoal bristles, lying on a plain kraft box. |

### Men's Fashion

| File | Prompt |
|---|---|
| `products/men-s-linen-shirt.png` | A white linen men's shirt on an invisible mannequin, relaxed fit, rolled sleeves. |
| `products/men-s-chino-trousers.png` | Khaki cotton chino trousers, neatly folded, with the waistband showing. |
| `products/unisex-fleece-hoodie.png` | A charcoal grey plain fleece hoodie laid flat, with no print. |

### Women's Fashion

| File | Prompt |
|---|---|
| `products/women-s-cotton-kurta.png` | An indigo cotton kurta with a subtle block-print pattern on an invisible mannequin. |
| `products/women-s-linen-dress.png` | A terracotta midi linen dress with short sleeves on an invisible mannequin. |

### Kids' Fashion

| File | Prompt |
|---|---|
| `products/kids-printed-t-shirt.png` | A yellow kids' cotton T-shirt with a simple printed sun shape, laid flat. |

### Footwear

| File | Prompt |
|---|---|
| `products/canvas-sneakers.png` | A pair of white low-top canvas sneakers with white laces and a gum sole. No logo. |
| `products/leather-sandals.png` | A pair of tan leather men's sandals with two straps. |

### Home & Kitchen

| File | Prompt |
|---|---|
| `products/lavender-soy-candle.png` | A soy candle in an amber glass jar with a wooden wick, lit, with dried lavender beside it. Blank label. |
| `products/ceramic-coffee-mug-350ml.png` | A matte sage-green handmade ceramic mug with a speckled glaze. |
| `products/cotton-bath-towel.png` | A folded thick oat-coloured cotton bath towel with a woven border. |
| `products/bamboo-cutting-board.png` | A rectangular bamboo cutting board with a handle hole, with a few herbs on it. |
| `products/copper-water-bottle-1l.png` | A polished hammered copper water bottle with a copper cap. |

### Accessories

| File | Prompt |
|---|---|
| `products/canvas-tote-bag.png` | A natural cream canvas tote bag with sturdy handles, standing upright. Plain, no print. |
| `products/leather-wallet.png` | A brown leather bifold wallet, slightly open to show the card slots. No logo. |
| `products/cotton-socks-3-pairs.png` | Three pairs of rolled cotton socks in sage, oat and charcoal. |

---

## What the demo shop contains

| Area | What is there |
|---|---|
| Shop | Veluno Lifestyle Pvt Ltd, Bengaluru. Dummy GSTIN `29AAAAA0000A1ZY`, CGST/SGST, receipt header and footer, invoice prefix VEL, 80 mm receipts |
| Modules | All four on: sizes and colours, barcode labels, stock counts, batches and expiry |
| Stores | Veluno Koramangala (main) and Veluno Indiranagar (branch, with its own stock and a cheaper mug) |
| Catalogue | 9 categories, 6 brands, 5 units, 6 attributes (size, colour, department, season, fabric, size system) |
| Products | 34 products, 77 sellable items. Includes: loose goods sold by the kg, packaged goods with MRP, batch and expiry goods (honey, kombucha, wellness), clothes and shoes in sizes and colours, home goods |
| Contacts | 4 suppliers with GSTINs (one in Maharashtra, so IGST). 14 customers: one business customer with a GSTIN, and 3 newsletter subscribers |
| Purchases | Paid, part paid and unpaid. One part received (SEED-MI-P05), one still on order (SEED-MI-P06), and the branch opening stock (60 % paid) |
| Sales | About 78 over the last 30–45 days: cash, UPI, card, split payment with a discount, 3 credit sales (one overdue), one paid partly with store credit, one pending order. Plus 2 returns and a size exchange |
| Money owed | Credit limits, a dues payment from the business customer, a ₹500 store credit |
| Stock | Low-stock items, a manual adjustment, a finished stock count with a difference, an open stock count, and a parked (held) cart |
| Batches | Batches near expiry, one expired batch, units on hold (quarantine), a recalled batch, a damaged write-off |
| Staff | A "Store Manager" role, `manager@mintobill.com` (Store Manager) and `cashier@mintobill.com` (Biller) |
| Online shop | On for both stores. Every product published, 8 featured in each store (Indiranagar's from its own stock) |
| Email | One campaign **draft**, "New Year at Veluno". It is never sent |

**Emails:** The seed sends no email.
- Receipts go only to customers with an email address. Only the 3 subscribers have one (`@example.com`), and they never buy.
- Staff are created with a password, so no invite email goes out.
- The only email is the shop's welcome email to the owner (`support.mintobill@gmail.com` on the live shop). It is sent when the shop is created.

## Running the seed

1. **Create the shop** on the server, or in the Super Admin console: slug `veluno`, name `Veluno`, an owner email whose inbox you can open (it can't be changed later).
   ```sh
   posctl tenant provision --slug veluno --name "Veluno" --owner-email <owner email> --owner-name "Veluno" --plan trial
   ```
   - Use the plan `trial` (the live site has no `custom` plan). Growth and Shop Pro start read-only until paid, and the seed can't run on a read-only shop.
2. **Set the owner's password** from the welcome email link.
   - The app needs **at least 12 characters**.
3. **Generate the pictures** into `demo-images/`.
4. **Run the seed.** Go 1.27, or Docker with `golang:1.27`:
   ```sh
   cd backend
   SEED_PASSWORD='<owner password>' SEED_STAFF_PASSWORD='<12+ chars>' \
     go run ./tools/seed -kind veluno -url https://veluno.mintobill.com \
     -email <owner email> -images ../demo-images
   ```
   - It is safe to run again: it only adds what is missing.
