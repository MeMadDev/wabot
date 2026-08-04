// Shared token vocabulary for order-update messages. ONE source so the in-window
// free-form editor (Block A) and the out-of-window template editor (the modal) can't
// drift apart. The server resolves each token at send time.

export interface TokenOption {
  token: string;
  label: string;
}

// The 6 tokens the in-window free-form message may use. tracking_link fills in once a
// courier is connected; review_link once Google Reviews is connected.
export const FREEFORM_TOKENS: TokenOption[] = [
  { token: "{customer_name}", label: "Customer name" },
  { token: "{order_number}", label: "Order number" },
  { token: "{amount}", label: "Amount" },
  { token: "{tracking_link}", label: "Tracking link" },
  { token: "{store_name}", label: "Store name" },
  { token: "{review_link}", label: "Review link" },
];

// The CLOSED set an out-of-window template may use — mirrors the backend
// marketing.draftTokenKind (only these order-bindable tokens pass ConvertBody).
// tracking_link/review_link are intentionally excluded: they aren't order-bindable.
export const TEMPLATE_TOKENS: TokenOption[] = [
  { token: "{customer_name}", label: "Customer name" },
  { token: "{order_number}", label: "Order number" },
  { token: "{amount}", label: "Amount" },
  { token: "{store_name}", label: "Store name" },
];

// Sample values used only to render the WhatsApp preview (never sent).
export const SAMPLE: Record<string, string> = {
  "{customer_name}": "Aarav",
  "{order_number}": "1042",
  "{amount}": "₹1,299",
  "{tracking_link}": "track.smartseller.in/o/1042",
  "{store_name}": "Aria Store",
  "{review_link}": "g.page/r/review",
};

// resolveTokens fills a {token} body with the sample values for previewing.
export function resolveTokens(body: string): string {
  return body.replace(
    /\{(customer_name|order_number|amount|tracking_link|store_name|review_link)\}/g,
    (m) => SAMPLE[m] ?? m,
  );
}

// Meta template body cap (mirrors LIMITS.body / the Go validator).
export const BODY_MAX = 1024;
