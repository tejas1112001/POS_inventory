package main

// Veluno: the demo shop. One lifestyle store that uses every part of the
// app at once: loose goods sold by weight, packaged goods with MRP, food
// and wellness products with batches and expiry, clothes and shoes with
// sizes and colours, home goods, two stores, staff, credit, store credit,
// stock counts, the online shop and an email campaign draft.
//
// Every name, brand, phone number and GSTIN here is made up. The GSTINs
// use dummy PANs (AAAAA0000A ...) with a valid check digit.

func velunoData() shopData {
	pantry, bev, well, men, women, kids, foot, home, acc := "Gourmet Pantry", "Tea & Coffee", "Wellness & Care",
		"Men's Fashion", "Women's Fashion", "Kids' Fashion", "Footwear", "Home & Kitchen", "Accessories"
	kg, pcs, pair, btl, pack := "Kilogram", "Piece", "Pair", "Bottle", "Pack"
	p := func(name, cat, brand, unit, hsn string, tax, price, mrp float64) product {
		return product{name: name, cat: cat, brand: brand, unit: unit, hsn: hsn, tax: tax, price: price, mrp: mrp}
	}
	// tracked: batches with expiry
	t := func(name, cat, brand, unit, hsn string, tax, price, mrp float64) product {
		x := p(name, cat, brand, unit, hsn, tax, price, mrp)
		x.tracked = true
		return x
	}
	loose := func(name, hsn string, tax, price float64) product {
		return product{name: name, cat: pantry, brand: "Veluno Essentials", unit: kg, hsn: hsn, tax: tax, price: price, loose: true}
	}
	fa := func(dept, season, fabric string) map[string]string {
		return map[string]string{"department": dept, "season": season, "fabric": fabric}
	}
	shoe := func(dept string) map[string]string {
		return map[string]string{"department": dept, "season": "All season", "size_system": "UK"}
	}
	feat := func(x product) product { x.featured = true; return x }
	buy := func(x product, q float64) product { x.buy = q; return x }
	return shopData{
		categories: []string{pantry, bev, well, men, women, kids, foot, home, acc},
		brands:     []string{"Veluno Essentials", "Terra Organics", "PureLeaf Wellness", "Loomcraft", "StrideOn", "Hearth & Co"},
		units:      [][2]string{{kg, "kg"}, {pcs, "pc"}, {pair, "pr"}, {btl, "btl"}, {pack, "pk"}},
		suppliers: []party{
			{name: "Terra Organics Distributors", phone: "9845011201", address: "14 APMC Yard, Yeshwanthpur", city: "Bengaluru", gstin: gstin("29AAAAB0001A1Z"), stateCode: "29"},
			{name: "PureLeaf Health Supplies", phone: "9845011202", address: "Plot 22, Peenya Industrial Area", city: "Bengaluru", gstin: gstin("29AAAAC0002A1Z"), stateCode: "29"},
			{name: "Loomcraft Apparel Pvt Ltd", phone: "9822011203", address: "Unit 5, Textile Park, Bhiwandi", city: "Thane", gstin: gstin("27AAAAD0003A1Z"), stateCode: "27"},
			{name: "Hearth & Co Home Goods", phone: "9845011204", address: "88 Old Madras Road", city: "Bengaluru", gstin: gstin("29AAAAE0004A1Z"), stateCode: "29"},
		},
		customers: []party{
			{name: "Ananya Krishnan", phone: "9845000201", address: "Flat 302, Palm Grove, Koramangala", city: "Bengaluru"},
			{name: "Rohan Desai", phone: "9845000202", address: "17 6th Cross, Indiranagar", city: "Bengaluru"},
			{name: "Kavya Reddy", phone: "9845000203", address: "B-45 Prestige Shantiniketan, Whitefield", city: "Bengaluru"},
			{name: "Arjun Nair", phone: "9845000204", address: "9 Church Street", city: "Bengaluru"},
			{name: "Meera Iyer", phone: "9845000205", address: "21 3rd Main, Jayanagar", city: "Bengaluru"},
			{name: "Siddharth Rao", phone: "9845000206", address: "C-11 Sobha Dream Acres, HSR Layout", city: "Bengaluru"},
			{name: "Farah Siddiqui", phone: "9845000207", address: "4 Richmond Town", city: "Bengaluru"},
			{name: "Vikram Hegde", phone: "9845000208", address: "56 Malleshwaram 8th Cross", city: "Bengaluru"},
			{name: "Pooja Shetty", phone: "9845000209", address: "12 BTM 2nd Stage", city: "Bengaluru"},
			{name: "Karthik Menon", phone: "9845000210", address: "33 Frazer Town", city: "Bengaluru"},
			// A business customer with a GSTIN: B2B lines in the GST report.
			{name: "Brightside Cafe LLP", phone: "9845000211", address: "2 Lavelle Road", city: "Bengaluru",
				gstin: gstin("29AAAAF0005A1Z"), stateCode: "29", legal: "Brightside Cafe LLP"},
			// Newsletter subscribers: they have an email and marketing consent,
			// so they make the campaign audience. They never buy in the seed,
			// so no receipt email is ever sent (example.com takes no mail).
			{name: "Nisha Varma", phone: "9845000212", address: "7 Sadashivanagar", city: "Bengaluru", email: "nisha.varma@example.com"},
			{name: "Aditya Kulkarni", phone: "9845000213", address: "40 Basavanagudi", city: "Bengaluru", email: "aditya.k@example.com"},
			{name: "Sana Sheikh", phone: "9845000214", address: "15 Cooke Town", city: "Bengaluru", email: "sana.sheikh@example.com"},
		},
		alert: 5,
		sales: 60,
		products: []product{
			// Gourmet pantry: loose by the kg, packaged with MRP, honey with batches.
			loose("Organic Basmati Rice (loose)", "1006", 0, 140),
			loose("Mixed Dry Fruits (loose)", "0813", 5, 1200),
			feat(p("Cold-Pressed Groundnut Oil 1L", pantry, "Terra Organics", btl, "1508", 5, 289, 320)),
			p("Organic Jaggery Powder 500g", pantry, "Terra Organics", pack, "1701", 5, 120, 135),
			p("Premium Almonds 250g", pantry, "Veluno Essentials", pack, "0802", 5, 299, 340),
			p("Rolled Oats 1kg", pantry, "Terra Organics", pack, "1104", 5, 199, 225),
			feat(p("70% Dark Chocolate 100g", pantry, "Veluno Essentials", pcs, "1806", 18, 175, 199)),
			t("Wild Forest Honey 500g", pantry, "Terra Organics", btl, "0409", 5, 349, 399),
			// Tea and coffee.
			p("Assam Gold Tea 250g", bev, "Terra Organics", pack, "0902", 5, 220, 250),
			feat(p("Arabica Filter Coffee 500g", bev, "Veluno Essentials", pack, "0901", 5, 420, 460)),
			t("Cold Brew Coffee Can 250ml", bev, "Veluno Essentials", pcs, "2101", 18, 99, 110),
			t("Ginger Kombucha 330ml", bev, "Terra Organics", btl, "2202", 12, 149, 165),
			// Wellness: batches and expiry (earliest expiry sold first).
			t("Vitamin C 1000mg Effervescent (20)", well, "PureLeaf Wellness", pack, "2106", 18, 299, 349),
			feat(t("Multivitamin Gummies (30)", well, "PureLeaf Wellness", btl, "2106", 18, 499, 549)),
			t("Sunscreen SPF 50 50ml", well, "PureLeaf Wellness", btl, "3304", 18, 449, 499),
			t("Aloe Vera Gel 150ml", well, "PureLeaf Wellness", btl, "3304", 18, 199, 225),
			p("Herbal Hand Wash 250ml", well, "PureLeaf Wellness", btl, "3401", 18, 129, 149),
			p("Bamboo Toothbrush (Pack of 2)", well, "Veluno Essentials", pack, "9603", 18, 149, 170),
			// Fashion: sizes and colours.
			{name: "Men's Linen Shirt", cat: men, brand: "Loomcraft", unit: pcs, hsn: "6205", tax: 5, price: 1499, mrp: 1799, article: "MLS-01",
				sizes: []string{"S", "M", "L", "XL"}, colours: []string{"White", "Sage Green"}, attrs: fa("Men", "Spring/Summer", "Linen"), featured: true},
			{name: "Men's Chino Trousers", cat: men, brand: "Loomcraft", unit: pcs, hsn: "6203", tax: 5, price: 1699, mrp: 1999, article: "MCT-01",
				sizes: []string{"M", "L", "XL"}, colours: []string{"Khaki", "Navy"}, attrs: fa("Men", "All season", "Cotton twill")},
			{name: "Women's Cotton Kurta", cat: women, brand: "Loomcraft", unit: pcs, hsn: "6211", tax: 5, price: 1199, mrp: 1399, article: "WCK-01",
				sizes: []string{"S", "M", "L", "XL"}, colours: []string{"Indigo", "Mustard"}, attrs: fa("Women", "All season", "Cotton"), featured: true},
			{name: "Women's Linen Dress", cat: women, brand: "Loomcraft", unit: pcs, hsn: "6204", tax: 5, price: 1999, mrp: 2299, article: "WLD-01",
				sizes: []string{"S", "M", "L"}, colours: []string{"Terracotta", "Ivory"}, attrs: fa("Women", "Spring/Summer", "Linen")},
			{name: "Unisex Fleece Hoodie", cat: men, brand: "Loomcraft", unit: pcs, hsn: "6110", tax: 18, price: 2499, mrp: 2799, article: "UFH-01",
				sizes: []string{"M", "L", "XL"}, colours: []string{"Charcoal"}, attrs: fa("Unisex", "Autumn/Winter", "Cotton fleece")},
			{name: "Kids' Printed T-shirt", cat: kids, brand: "Loomcraft", unit: pcs, hsn: "6109", tax: 5, price: 399, mrp: 449, article: "KPT-01",
				sizes: []string{"XS", "S", "M"}, colours: []string{"Yellow", "Sky Blue"}, attrs: fa("Kids", "Spring/Summer", "Cotton")},
			// Footwear: UK sizes.
			{name: "Canvas Sneakers", cat: foot, brand: "StrideOn", unit: pair, hsn: "6404", tax: 5, price: 1799, mrp: 1999, article: "CSN-01",
				sizes: []string{"6", "7", "8", "9", "10"}, colours: []string{"White", "Black"}, attrs: shoe("Unisex"), featured: true},
			{name: "Leather Sandals", cat: foot, brand: "StrideOn", unit: pair, hsn: "6403", tax: 5, price: 1299, mrp: 1499, article: "LSD-01",
				sizes: []string{"6", "7", "8", "9"}, colours: []string{"Tan"}, attrs: shoe("Men")},
			// Home and kitchen.
			feat(p("Lavender Soy Candle", home, "Hearth & Co", pcs, "3406", 18, 549, 599)),
			p("Ceramic Coffee Mug 350ml", home, "Hearth & Co", pcs, "6912", 18, 349, 399),
			p("Cotton Bath Towel", home, "Hearth & Co", pcs, "6302", 5, 699, 799),
			p("Bamboo Cutting Board", home, "Hearth & Co", pcs, "4419", 18, 799, 899),
			feat(p("Copper Water Bottle 1L", home, "Hearth & Co", btl, "7418", 18, 1299, 1499)),
			// Accessories (two on low stock).
			p("Canvas Tote Bag", acc, "Veluno Essentials", pcs, "4202", 18, 499, 599),
			buy(p("Leather Wallet", acc, "Loomcraft", pcs, "4202", 18, 999, 1199), 6),
			buy(p("Cotton Socks (3 pairs)", acc, "Loomcraft", pack, "6115", 5, 299, 349), 7),
		},
	}
}

// gstin adds the check character to the first 14 characters of a GSTIN.
func gstin(first14 string) string {
	const alpha = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	sum := 0
	for i, ch := range first14 {
		v := 0
		for k, a := range alpha {
			if a == ch {
				v = k
			}
		}
		w := 1
		if i%2 == 1 {
			w = 2
		}
		x := v * w
		sum += x/36 + x%36
	}
	return first14 + string(alpha[(36-sum%36)%36])
}
