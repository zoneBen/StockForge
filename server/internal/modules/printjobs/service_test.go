package printjobs

import "testing"

func TestQueueRenderInputRendersOneCopy(t *testing.T) {
	input := queueRenderInput("SALES_ORDER", "42", "7", "server-queue:mobile", nil)
	if input.Copies != 1 {
		t.Fatalf("Copies = %d, want 1 (dispatcher owns copies)", input.Copies)
	}
	if input.DocType != "SALES_ORDER" || input.DocID != "42" ||
		input.TemplateID != "7" || input.Device != "server-queue:mobile" {
		t.Fatalf("input = %+v", input)
	}
}
