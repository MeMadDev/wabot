package bot

import "fmt"

// sampleImg returns a stable, keyword-matched web image (loremflickr) so seeded
// sample products look real and on-theme. The `lock` pins a specific image so the
// URL stays stable across loads (no random swap on every view).
func sampleImg(keyword string, lock int) string {
	return fmt.Sprintf("https://loremflickr.com/800/600/%s?lock=%d", keyword, lock)
}

// SampleProductsFor returns a small set of theme-matched STARTER products for a
// business type. Used to seed a workspace catalogue at website generation when the
// owner hasn't added any products yet — so the generated site never looks empty.
// They are REAL, editable products (active) that the owner replaces in Products;
// images are pulled from the web by keyword to match the template's theme.
func SampleProductsFor(businessType string) []Product {
	switch businessType {
	case "food", "homemade":
		return []Product{
			{Name: "Veg Biryani", Price: "₹220", Category: "Mains", Description: "Fragrant basmati rice with spiced vegetables.", ImageURL: sampleImg("biryani", 11)},
			{Name: "Paneer Tikka", Price: "₹240", Category: "Starters", Description: "Char-grilled cottage cheese with peppers.", ImageURL: sampleImg("paneer,tikka", 12)},
			{Name: "Butter Naan", Price: "₹45", Category: "Breads", Description: "Soft tandoori naan brushed with butter.", ImageURL: sampleImg("naan,bread", 13)},
			{Name: "Gulab Jamun", Price: "₹90", Category: "Desserts", Description: "Warm milk dumplings in rose syrup.", ImageURL: sampleImg("gulab,jamun,dessert", 14)},
		}
	case "services", "clinic":
		return []Product{
			{Name: "Haircut & Styling", Price: "₹499", Kind: "service", Category: "Hair", Description: "Wash, cut and blow-dry by our stylists.", ImageURL: sampleImg("salon,haircut", 21)},
			{Name: "Bridal Makeup", Price: "₹6,999", Kind: "service", Category: "Makeup", Description: "Complete bridal look with a trial session.", ImageURL: sampleImg("bridal,makeup", 22)},
			{Name: "Facial & Cleanup", Price: "₹899", Kind: "service", Category: "Skin", Description: "Deep-cleanse facial for glowing skin.", ImageURL: sampleImg("facial,spa", 23)},
			{Name: "Head Massage", Price: "₹399", Kind: "service", Category: "Wellness", Description: "Relaxing therapeutic oil head massage.", ImageURL: sampleImg("massage,spa", 24)},
		}
	case "personal", "portfolio":
		return []Product{
			{Name: "Portrait Session", Price: "₹2,500", Kind: "service", Category: "Photography", Description: "1-hour studio portrait shoot, 10 edited photos.", ImageURL: sampleImg("portrait,photography", 31)},
			{Name: "Wedding Shoot", Price: "₹35,000", Kind: "service", Category: "Photography", Description: "Full-day wedding coverage with an album.", ImageURL: sampleImg("wedding,photography", 32)},
			{Name: "Product Photography", Price: "₹500", Kind: "service", Category: "Commercial", Description: "Clean e-commerce product shots, per image.", ImageURL: sampleImg("product,camera", 33)},
		}
	case "grocery":
		return []Product{
			{Name: "Fresh Veg Box", Price: "₹299", Category: "Vegetables", Description: "Weekly box of seasonal vegetables.", ImageURL: sampleImg("vegetables", 41)},
			{Name: "Organic Fruit Basket", Price: "₹449", Category: "Fruits", Description: "Hand-picked seasonal fruits.", ImageURL: sampleImg("fruits", 42)},
			{Name: "Dairy Pack", Price: "₹180", Category: "Dairy", Description: "Milk, paneer and curd combo.", ImageURL: sampleImg("dairy,milk", 43)},
			{Name: "Atta & Staples", Price: "₹350", Category: "Staples", Description: "Wheat flour, rice and pulses.", ImageURL: sampleImg("grains,flour", 44)},
		}
	case "luxe":
		return []Product{
			{Name: "Diamond Ring", Price: "₹45,000", Category: "Rings", Description: "18k gold solitaire ring.", ImageURL: sampleImg("diamond,ring", 51)},
			{Name: "Gold Necklace", Price: "₹85,000", Category: "Necklaces", Description: "Handcrafted temple-design necklace.", ImageURL: sampleImg("gold,necklace,jewellery", 52)},
			{Name: "Designer Lehenga", Price: "₹22,000", Category: "Couture", Description: "Embroidered bridal lehenga.", ImageURL: sampleImg("lehenga,fashion", 53)},
		}
	default: // general, retail
		return []Product{
			{Name: "Cotton Kurti", Price: "₹799", Category: "Apparel", Description: "Breathable everyday cotton kurti.", ImageURL: sampleImg("kurti,fashion", 61)},
			{Name: "Silk Saree", Price: "₹2,499", Category: "Apparel", Description: "Handwoven silk saree with a blouse piece.", ImageURL: sampleImg("saree", 62)},
			{Name: "Leather Handbag", Price: "₹1,299", Category: "Accessories", Description: "Compact everyday handbag.", ImageURL: sampleImg("handbag", 63)},
			{Name: "Embroidered Juttis", Price: "₹699", Category: "Footwear", Description: "Handcrafted ethnic juttis.", ImageURL: sampleImg("shoes,footwear", 64)},
		}
	}
}
