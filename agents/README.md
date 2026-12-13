# Agents

All our AI agents, in one app. Each is a [LangGraph](https://docs.langchain.com/oss/javascript/langgraph/overview) graph: code decides every step, and the model only makes the judgment calls. They use Gemini Flash-Lite on its free tier. A person reviews what they produce.

| Agent                                         | What it does                                                                          |
| --------------------------------------------- | ------------------------------------------------------------------------------------- |
| [`consultancy-leads`](src/consultancy-leads/) | Judges which companies fit what we sell, and adds the good ones to the lead dashboard |

```sh
make agent                    # the sample companies with the fake model: no key, no internet
make agent-gemini             # the sample companies with the real Gemini, free
make agent ARGS="--help"      # the agent's options
```

## Using the real Gemini locally, for free

1. In [Google AI Studio](https://aistudio.google.com/apikey), create an API key in a **new Google project used only for this**. Don't use one of our GCP projects: they have billing.
2. Check that the key's project shows the free tier. **Never link a billing account to it**: that moves it to the paid tier. Without one it can't cost money; at a limit, Gemini refuses the request.
3. Look up the project's limits for Flash-Lite in AI Studio, and keep `GEMINI_MAX_PER_MINUTE` and `GEMINI_MAX_PER_DAY` below them.
4. Put the key in `.env` at the repo root as `GEMINI_API_KEY=...`, never in git.
5. Run `make agent-gemini`. The three sample companies use three requests.

- The agents can call only the free Flash-Lite models listed in [`gemini.ts`](src/shared/gemini.ts); `GEMINI_MODEL` picks another from that list.
- Requests are counted in `agents/.data/`, so the daily limit holds across runs on one machine. It resets at midnight Pacific, like Google's. `AGENT_DATA_DIR` moves the folder.
- Google may use free tier prompts to improve its products, and people may read them. Send only public information.
- Tests and CI never call Gemini.

## consultancy-leads

```
next company -> already a lead? -> read website -> judge fit -> check -> save -> next company
```

1. **Already a lead?** With `--save`, it skips companies the lead service already has.
2. **Read website:** the home page and up to two pages about quotes, orders, services or jobs. It follows robots.txt and stays on the company's own site. Emails and phone numbers are removed; names can't be found reliably, so it avoids team and contact pages.
3. **Judge fit:** Gemini scores the company against [`profile.ts`](src/consultancy-leads/profile.ts), which says what we sell and who we want. Edit that file to change who it looks for.
4. **Check:** a company counts only if its score is at least `--min-fit` (60) and at least one quote really is on its website.
5. **Save:** with `--save`, good fits go to the lead service as new leads from the research agent, with the score, reasons and quotes in the notes.

To judge real companies, list them in a file and check the results before saving:

```json
[{ "name": "Acme Signs", "domain": "acme.example" }]
```

```sh
make agent-gemini ARGS="--companies companies.json"
make agent-gemini ARGS="--companies companies.json --save"   # needs the lead service (make dev)
```

It doesn't find companies by itself yet: choosing a permitted source is the next part of #87. Check that you may use the sites and lists you give it.

## Adding an agent

1. Create `src/<name>/` with an `index.ts` that exports `run(args)`, and add it to [`main.ts`](src/main.ts).
2. Build it as a graph of small steps, with the model behind a function that has a fake version.
3. Call Gemini only through `gemini()` in `src/shared/`, so it shares the request limits.
