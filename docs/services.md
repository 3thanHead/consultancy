# Services

What the consultancy sells, who each service is for, and the signs that a business needs it. Sales, the website and the AI agents all work from this page: the leads agent (`apps/agents`) reads it on every run to decide which companies to look for and why they'd buy. Each `##` heading is one service, and the leads agent tags every lead with the heading it matched, so keep the headings short and stable. The website's services page and home page (`apps/site/src/content/services.ts`) list the same services in the same order, in words written for visitors; a test fails if they drift.

This is a first draft for the owner to edit. How the work is sold, priced and delivered is in [business-process.md](business-process.md).

## Who we work with

Small and mid-sized businesses, roughly 5 to 200 people, whose owner or operations lead feels the pain directly and can decide quickly. They run on spreadsheets, paper, group texts, email threads, or several apps that don't talk to each other, and off-the-shelf software either doesn't fit how they work or needs too much glue around it.

Not a fit: consumers, solo hobby projects, large enterprises with their own IT departments, software companies that build their own product, and businesses that an existing tool would already serve well (we recommend that tool instead).

## Custom business apps

Web apps built around how a business actually works: job tracking, scheduling, quoting, inventory, dispatch, intake and approvals, replacing the spreadsheet or whiteboard at the center of the business.

Signs a business needs it:

- Its site or job ads mention spreadsheets, paper forms, phone or email ordering, or manual scheduling.
- It runs a process with several steps and people (field crews, jobs, bookings, orders) with no system shown for it.
- It's growing: new locations, hiring office or operations staff, more service lines.

## Customer portals

A place where a business's own customers sign in to book, order, track a job, see documents and invoices, or send requests, instead of calling or emailing.

Signs a business needs it:

- Customers have to call, email or fill in a PDF to book, order, reorder or check status.
- It serves repeat business clients (B2B), such as suppliers, distributors, service contractors, property managers or agencies.
- It shares documents, quotes or reports with customers by email.

## Integrations and automation

Connecting the tools a business already uses (accounting, CRM, e-commerce, scheduling, payments, email) so data moves by itself, and automating the repetitive steps between them.

Signs a business needs it:

- It lists several separate tools (for example QuickBooks, Shopify, a booking app and a CRM) with no sign that they're connected.
- Staff re-type the same data between systems, or reconcile them by hand.
- Online forms that end in an email inbox.

## AI assistants

AI built into the business's own workflows: answering customer questions from their own information, drafting quotes or documents, sorting incoming requests, and pulling data out of emails, forms and PDFs, always with a person approving the result.

Signs a business needs it:

- A high volume of repetitive inquiries, documents or requests handled by hand.
- Knowledge locked in documents, manuals or a few experienced people.

## Managed hosting and support

We run what we build: hosting, monitoring, backups, security updates, and an included monthly allowance of changes, with a monthly report. The client owns the code and data and can take them elsewhere at any time.

Signs a business needs it:

- No in-house developer or IT staff.
- An old custom system or website that nobody maintains anymore.
