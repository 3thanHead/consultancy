// What we sell, for the services page (/services) and the home page's
// "More we build". The services and their order are the `##` headings of
// docs/services.md (services.test.ts keeps them in step); the wording here is
// for visitors, and the doc's is for sales and the leads agent.
//
// No prices, timelines or plan terms: those wait for pricing (ticket 20) and the
// legal review (ticket 437). What an engagement looks like stays within what the
// home page already promises: a scope agreed in writing, testing on real
// cases, ownership of what we build, and optional monthly maintenance.

export type Service = {
  // The anchor on /services: /services#<id>.
  id: string;
  title: string;
  // One line, for the home page.
  summary: string;
  description: string;
  signs: string[];
  engagement: string;
};

export const services: Service[] = [
  {
    id: "custom-business-apps",
    title: "Custom business apps",
    summary:
      "Web apps built around how you work, replacing the spreadsheet at the center of the business.",
    description:
      "A web app built around how your business actually works: job tracking, scheduling, quoting, inventory, dispatch, intake or approvals. It replaces the spreadsheet or whiteboard everyone depends on.",
    signs: [
      "Your business runs on a spreadsheet, a whiteboard or paper forms.",
      "Orders, bookings or schedules arrive by phone or email and are typed in by hand.",
      "Work passes through several people and steps, such as crews, jobs or orders, with nothing tying them together.",
      "You're growing: new locations, more staff or new service lines.",
    ],
    engagement:
      "We start with the process that matters most and agree the first version's scope in writing before work starts. Your team tries it on real work before it goes live, and you own what we build. Monthly maintenance is optional.",
  },
  {
    id: "customer-portals",
    title: "Customer portals",
    summary:
      "A place where your customers book, order, track jobs and see documents without calling.",
    description:
      "A place where your own customers sign in to book, order, track a job, see documents and invoices, or send a request, instead of calling or emailing you.",
    signs: [
      "Customers call, email or fill in a PDF to book, order, reorder or check on a job.",
      "You serve repeat business customers, such as suppliers, contractors, property managers or agencies.",
      "You send quotes, documents or reports to customers by email.",
    ],
    engagement:
      "We scope the first things your customers should be able to do for themselves, and connect the portal to the records you already keep. It's tested on real cases before your customers see it, and you own what we build. Monthly maintenance is optional.",
  },
  {
    id: "integrations-and-automation",
    title: "Integrations and automation",
    summary: "Connect the tools you already use so data moves by itself.",
    description:
      "We connect the tools you already use, such as accounting, CRM, online store, scheduling, payments and email, so data moves between them by itself, and automate the repetitive steps in between.",
    signs: [
      "You use several tools that don't share their data.",
      "Staff type the same details into more than one system, or reconcile them by hand.",
      "Online forms land in an inbox for someone to copy out.",
    ],
    engagement:
      "We map one workflow with you: what comes in, who decides, and where the results go. Then we connect the tools and automate the steps, with your people reviewing the exceptions. It's a fixed scope for one workflow, agreed in writing.",
  },
  {
    id: "ai-assistants",
    title: "AI assistants",
    summary:
      "AI that answers questions, drafts documents and sorts requests, with a person approving the result.",
    description:
      "AI built into your own workflows: answering customer questions from your own information, drafting quotes and documents, sorting incoming requests, and pulling the details out of emails, forms and PDFs. A person always approves the result.",
    signs: [
      "Your team handles the same questions, documents or requests again and again.",
      "What people need to know lives in documents, manuals or a few experienced people's heads.",
    ],
    engagement:
      "We start with one job and agree with you what the assistant may do, what a person approves, and what it can see. It's tested on your real cases before it goes live, and you own what we build. Monthly maintenance is optional.",
  },
  {
    id: "managed-hosting-and-support",
    title: "Managed hosting and support",
    summary:
      "We run what we build, with monitoring, backups and a monthly report. You keep the code and data.",
    description:
      "We run what we build for you: hosting, monitoring, backups, security updates and small changes, with a report each month. You own the code and data, and can take them elsewhere at any time.",
    signs: [
      "You have no developer or IT staff of your own.",
      "You have an older custom system or website that nobody maintains anymore.",
    ],
    engagement:
      "A monthly plan for the workflows and apps in your agreement. It covers monitoring, failed runs, connector upkeep and small adjustments; larger changes are quoted separately.",
  },
];

export const servicesPage = {
  title: "What we build",
  lead: "Most clients start with one automated workflow. When the work needs more, such as an app, a portal or an assistant, we build that too, and can run it for you.",
  fit: {
    title: "Who we work with",
    body: "Small and mid-sized businesses, roughly 5 to 200 people, where the owner or operations lead feels the problem directly and can decide quickly. Often the work runs on spreadsheets, paper, group texts, email threads, or apps that don't talk to each other.",
    notFit:
      "If a tool you can buy already does the job well, we'll say so and recommend it instead.",
  },
  signsTitle: "You might need this if",
  engagementTitle: "Typical engagement",
  closing: {
    title: "Not sure where to start?",
    body: "Tell us about the work your team does by hand, and we'll suggest what to build first. The first call is free.",
  },
};
