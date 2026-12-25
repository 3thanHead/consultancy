import { consultationPage, intakeFields, validateIntake, websiteDomain } from "./consultation";

const valid = {
  name: "Ana Silva",
  email: "ana@acme.example",
  company: "Acme",
  website: "",
  phone: "",
  workflow: "We copy vendor forms into the ERP by hand.",
};

test("a filled-in form has no errors, with or without the optional fields", () => {
  expect(validateIntake(valid)).toEqual({});
  expect(
    validateIntake({ ...valid, website: "https://www.acme.example", phone: "555 0100" }),
  ).toEqual({});
});

test("every required field left empty says what to enter", () => {
  const errors = validateIntake({
    name: " ",
    email: "",
    company: "",
    website: "",
    phone: "",
    workflow: "\n",
  });
  expect(errors).toEqual({
    name: consultationPage.fields.name.required,
    email: consultationPage.fields.email.required,
    company: consultationPage.fields.company.required,
    workflow: consultationPage.fields.workflow.required,
  });
});

test.each(["ana", "ana@", "ana@localhost", "Ana <ana@acme.example>", "ana @acme.example"])(
  "%s isn't an email address",
  (email) => {
    expect(validateIntake({ ...valid, email })).toEqual({
      email: consultationPage.errors.emailFormat,
    });
  },
);

test.each(["not a site", "ftp://acme.example", "https://ana:pw@acme.example", "acme"])(
  "%s isn't a website",
  (website) => {
    expect(validateIntake({ ...valid, website })).toEqual({
      website: consultationPage.errors.website,
    });
  },
);

test("each field has a length limit", () => {
  for (const field of intakeFields) {
    const { max } = consultationPage.fields[field];
    const errors = validateIntake({ ...valid, [field]: "a".repeat(max + 1) });
    expect(errors[field]).toBe(consultationPage.errors.tooLong(max));
  }
});

test("websiteDomain finds the domain a company is known by", () => {
  expect(websiteDomain("acme.example")).toBe("acme.example");
  expect(websiteDomain("WWW.Acme.Example")).toBe("acme.example");
  expect(websiteDomain("http://shop.acme.example:8080/")).toBe("shop.acme.example");
  expect(websiteDomain("https://acme.example/a?b=c#d")).toBe("acme.example");
  expect(websiteDomain("not a site")).toBeNull();
});
