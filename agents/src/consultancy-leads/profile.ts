// What the consultancy sells and to whom. The agent judges every company
// against this, so change it here to change who the agent looks for.
export const profile = {
  offer:
    "We automate the manual work between the software a business already uses, built around its own rules. " +
    "Each client starts with one fixed-price automation, then a monthly plan covers hosting, support and new requests.",
  services: [
    "workflow automation",
    "systems integration",
    "customer portals and other custom applications",
    "operational dashboards",
    "reading orders, quotes and forms from emails and PDFs",
    "replacing old spreadsheets, databases and internal tools",
  ],
  goodFit: [
    "A small or mid-sized business, roughly 10 to 50 staff, that is not a software company",
    "Its work follows detailed rules: pricing, approvals, exceptions or paperwork for each customer",
    "It takes orders, quotes or bookings by email, phone, fax or PDF form",
    "It advertises for a developer, or for repetitive office work such as order entry or reporting",
    "Commercial subcontractors, specialty distributors and custom product makers are the best fits",
  ],
  badFit: [
    "Software companies, IT consultancies and marketing agencies",
    "Healthcare, legal, banking, insurance and government",
    "Large companies with their own IT department",
    "Businesses whose customers already order and follow their work online",
  ],
};
