package petshop

import (
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
)

// Every sample is a valid owner template the builder can submit as is.
func TestSamplesValidateAsOwnerTemplates(t *testing.T) {
	got := Samples()
	if len(got) != 10 {
		t.Fatalf("samples = %d, want 5 purposes × 2 variants", len(got))
	}
	names := map[string]bool{}
	perPurpose := map[string][]Sample{}
	for _, s := range got {
		if err := marketing.ValidateOwnerTemplate(s.Template()); err != nil {
			t.Errorf("%s: %v", s.Name, err)
		}
		if names[s.Name] {
			t.Errorf("duplicate name %s", s.Name)
		}
		names[s.Name] = true
		if marketing.NormalizeTemplateName(s.Name) != s.Name {
			t.Errorf("%s is not a Meta template name", s.Name)
		}
		if n := marketing.TemplateVariableCount(s.Body); n != len(s.Variables) {
			t.Errorf("%s: body has %d variables, %d described", s.Name, n, len(s.Variables))
		}
		for i, v := range s.Variables {
			if v.Index != i+1 || v.Label == "" || v.Sample == "" {
				t.Errorf("%s: variable %d = %+v", s.Name, i, v)
			}
		}
		if !marketing.InboxTemplateShape(s.Template()) {
			t.Errorf("%s could not be sent from a chat once approved", s.Name)
		}
		perPurpose[s.Purpose] = append(perPurpose[s.Purpose], s)
	}
	for purpose, ss := range perPurpose {
		if len(ss) != 2 || ss[0].Variant != VariantEnglish || ss[1].Variant != VariantHinglish ||
			len(ss[0].Variables) != len(ss[1].Variables) {
			t.Errorf("%s: variants = %+v", purpose, ss)
		}
	}
}

// Founder decision 4: refill is MARKETING, the other four UTILITY.
func TestSampleCategories(t *testing.T) {
	want := map[string]string{
		SampleOrderReady: marketing.CategoryUtility, SampleAppointmentConfirmed: marketing.CategoryUtility,
		SampleGroomingReminder: marketing.CategoryUtility, SampleVaccinationDue: marketing.CategoryUtility,
		SampleRefillReminder: marketing.CategoryMarketing,
	}
	for _, s := range Samples() {
		if s.Category != want[s.Purpose] {
			t.Errorf("%s category = %s, want %s", s.Name, s.Category, want[s.Purpose])
		}
	}
}
