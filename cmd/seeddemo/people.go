package main

import "fmt"

// Demo people. Person n has phone demoPhone(n). Products customers are
// persons 0..39, Pets customers 32..71: persons 32..39 are customers of both
// modes (one profile, two memberships — the one-customer-tagged-by-mode rule).
const (
	productsFirst = 0
	productsCount = 40
	petsFirst     = 32
	petsCount     = 40
)

var firstNames = []string{
	"Aarav", "Priya", "Rohan", "Sneha", "Vikram", "Ananya", "Karan", "Pooja", "Arjun", "Neha",
	"Rahul", "Kavya", "Siddharth", "Ishita", "Manish", "Ritu", "Aditya", "Meera", "Nikhil", "Divya",
	"Harsh", "Simran", "Varun", "Tanvi", "Gaurav", "Shreya", "Amit", "Nandini", "Kunal", "Aishwarya",
	"Deepak", "Swati", "Yash", "Anjali", "Rajesh", "Payal",
}

var lastNames = []string{
	"Sharma", "Verma", "Gupta", "Agarwal", "Mehta", "Iyer", "Reddy", "Nair", "Kapoor", "Malhotra",
	"Chauhan", "Joshi", "Bansal", "Singh", "Khanna", "Saxena", "Bhatia", "Mishra", "Pandey", "Arora",
	"Sethi", "Chopra", "Tiwari", "Rastogi",
}

type person struct {
	N     int
	First string
	Name  string
	Phone string
}

func personAt(n int) person {
	f := firstNames[n%len(firstNames)]
	l := lastNames[(n*7+n/len(firstNames))%len(lastNames)]
	return person{N: n, First: f, Name: fmt.Sprintf("%s %s", f, l), Phone: demoPhone(n)}
}

func people(first, count int) []person {
	out := make([]person, count)
	for i := range out {
		out[i] = personAt(first + i)
	}
	return out
}

// pet is one demo pet (a subjects row).
type pet struct {
	Name, Species, Breed string
	AgeMonths            int
	WeightKg             float64
	Note                 string
}

var dogBreeds = []struct {
	breed  string
	weight float64
}{
	{"Labrador Retriever", 28}, {"Golden Retriever", 30}, {"German Shepherd", 32}, {"Indie", 18},
	{"Beagle", 12}, {"Shih Tzu", 6}, {"Pug", 8}, {"Pomeranian", 3}, {"Rottweiler", 42}, {"Cocker Spaniel", 13},
}

var catBreeds = []struct {
	breed  string
	weight float64
}{
	{"Persian", 4.5}, {"Indie", 3.8}, {"Siamese", 4}, {"Maine Coon", 6.5}, {"British Shorthair", 5},
}

var dogNames = []string{"Bruno", "Simba", "Coco", "Max", "Leo", "Rocky", "Bella", "Tiger", "Sheru", "Oreo", "Milo", "Zoe", "Buddy", "Luna", "Moti"}
var catNames = []string{"Kitty", "Mittens", "Snowy", "Ginger", "Billu", "Cleo", "Pumpkin", "Nala"}

var petNotes = []string{
	"Sensitive stomach, prefers grain-free food.",
	"Gets anxious during nail clipping, handle gently.",
	"Allergic to chicken based treats.",
	"Loves squeaky toys.",
	"Due for annual vaccination around Diwali.",
	"Long coat, grooming every 6 weeks.",
	"",
}

// petsOf returns 1 or 2 pets for pet-shop customer i (deterministic).
func petsOf(i int) []pet {
	n := 1
	if i%4 == 0 {
		n = 2
	}
	out := make([]pet, 0, n)
	for k := 0; k < n; k++ {
		j := i*3 + k*5
		if (i+k)%3 == 2 {
			b := catBreeds[j%len(catBreeds)]
			out = append(out, pet{Name: catNames[j%len(catNames)], Species: "cat", Breed: b.breed,
				AgeMonths: 6 + j%96, WeightKg: b.weight, Note: petNotes[j%len(petNotes)]})
			continue
		}
		b := dogBreeds[j%len(dogBreeds)]
		out = append(out, pet{Name: dogNames[j%len(dogNames)], Species: "dog", Breed: b.breed,
			AgeMonths: 3 + j%120, WeightKg: b.weight, Note: petNotes[j%len(petNotes)]})
	}
	return out
}
