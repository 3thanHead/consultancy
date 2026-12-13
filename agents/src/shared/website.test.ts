import { expect, test } from "vitest";
import { httpReader, isPublic, parse, redact } from "./website.ts";

const html = (body: string) =>
  new Response(body, { headers: { "Content-Type": "text/html; charset=utf-8" } });

function reader(site: Record<string, () => Response>, resolve = async () => ["93.184.216.34"]) {
  const asked: string[] = [];
  const read = httpReader({
    fetch: async (url) => {
      asked.push(String(url));
      return site[String(url)]?.() ?? new Response("", { status: 404 });
    },
    resolve,
    pause: async () => {},
  }).read;
  return { read, asked };
}

test("reads the home page and useful pages on the same site", async () => {
  const { read, asked } = reader({
    "https://acme.example/": () =>
      html(
        `<p>We make <b>signs</b></p><script>x()</script><a href="/quote#top">Quote</a>
         <a href="/team">Team</a><a href="https://other.example/jobs">Jobs</a>`,
      ),
    "https://acme.example/quote": () => html("<p>Email sales@acme.example for a quote</p>"),
  });
  const pages = await read("acme.example");
  expect(pages.map((p) => p.url)).toEqual(["https://acme.example/", "https://acme.example/quote"]);
  expect(pages[0]!.text).toContain("We make signs");
  expect(pages[0]!.text).not.toContain("x()");
  expect(pages[1]!.text).toBe("Email [email] for a quote");
  expect(asked).not.toContain("https://acme.example/team");
  expect(asked).not.toContain("https://other.example/jobs");
});

test("follows robots.txt", async () => {
  const { read, asked } = reader({
    "https://acme.example/robots.txt": () => new Response("User-agent: *\nDisallow: /"),
    "https://acme.example/": () => html("secret"),
  });
  await expect(read("acme.example")).rejects.toThrow("robots.txt");
  expect(asked).toEqual(["https://acme.example/robots.txt"]);
});

test("stops when robots.txt can't be read", async () => {
  const { read } = reader({
    "https://acme.example/robots.txt": () => new Response("", { status: 503 }),
  });
  await expect(read("acme.example")).rejects.toThrow("robots.txt can't be read");
});

test("follows redirects to www, and to nowhere else", async () => {
  const to = (location: string) => () => new Response(null, { status: 301, headers: { location } });
  const www = reader({
    "https://acme.example/": to("https://www.acme.example/"),
    "https://www.acme.example/": () => html("<p>Hello</p>"),
  });
  expect((await www.read("acme.example"))[0]!.text).toBe("Hello");

  const away = reader({ "https://acme.example/": to("https://other.example/") });
  await expect(away.read("acme.example")).rejects.toThrow("another site");
});

test("never reads private addresses", async () => {
  const { read, asked } = reader({}, async () => ["93.184.216.34", "169.254.169.254"]);
  await expect(read("acme.example")).rejects.toThrow("not a public website");
  expect(asked).toEqual([]);
  for (const ip of ["127.0.0.1", "10.1.2.3", "192.168.1.1", "::1", "fd00::1", "::ffff:10.0.0.1"]) {
    expect(isPublic(ip), ip).toBe(false);
  }
  expect(isPublic("2606:4700::1111")).toBe(true);
});

test("removes emails and phone numbers, and keeps other numbers", () => {
  expect(redact("Ana: ana.b+x@mail.acme.example, (614) 555-0100 or +44 20 7946 0958")).toBe(
    "Ana: [email], [phone] or [phone]",
  );
  expect(redact("Open 2020-2024, 1,500 parts, $12.50")).toBe("Open 2020-2024, 1,500 parts, $12.50");
});

test("survives odd links", () => {
  expect(
    parse(
      '<a href="https://[quote">x</a><a href="mailto:quote@a.example">y</a>',
      "https://a.example/",
    ).links,
  ).toEqual([]);
});
