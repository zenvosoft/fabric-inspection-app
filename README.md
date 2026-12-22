# Fabric Inspection App

Scores fabric rolls with the four-point system, draws a map of their defects and compares rolls and
deliveries with the limits of your contract.

**Status:** compiled with Go 1.27.5 and checked on Windows on 22 December 2026 by an automated run
through its pages, forms and API with test data, and by unit tests of the scoring with numbers worked out
by hand. It has not been used in production: score a few rolls on paper as well and compare.

## Features

- **Inspection page** for a tablet or computer at the machine: choose the defect, enter its position and size,
  and see its points before you record it.
- **Four-point scoring** by length, by the opening for holes, and four points for every yard or metre of a
  running defect. No yard or metre counts more than four points.
- **Results per 100 yd² or per 100 m²**, with the measured length and the average of up to three widths.
- **Defect map** of every roll with the position along and across the fabric, to print or to use in cutting.
- **Hints about the cause**: defects of one type that repeat at a regular distance, or lie on one line, are
  pointed out.
- **Limits are yours**: points of a roll, average of a delivery, share of rolls to inspect, missing length and
  missing width, in as many named sets as you need.
- **Deliveries** with a packing list from a CSV file, in metres or yards, and a random sample of rolls.
- **Decisions**: the result is proposed from the limits. A manager can decide otherwise, with a reason.
- **Shade groups and dye lots** of the inspected rolls with their metres.
- **Reports** by supplier and by defect type, metres missing against the tickets, and CSV export.
- **API** for cameras, keypads and other programs that send defects or read the map of a roll.

<!-- included -->
## Included in the application

- Setup page that creates the first administrator with a one-time code from the console
- Users with four roles, password change and an administrator page to manage them
- API tokens with their own role, which can be revoked at any time
- Audit trail of changes, with who, when and what
- Download of a backup of all records from the browser
- Pages that adapt to phones, tablets and wide screens, and a print layout
- One program file with all pages inside: no database server, no Node.js, no Docker, no third-party packages
<!-- /included -->

## Run

Needs Go 1.24 or later. There are no other dependencies.

    go run .

Open http://127.0.0.1:8153. On the first start, the console prints a setup code for creating the
administrator.

| Variable | Default | Purpose |
| --- | --- | --- |
| `ADDR` | `127.0.0.1:8153` | Address to listen on. Use `0.0.0.0:8153` to reach it from the machines |
| `DATA_DIR` | `data` | Folder for the records |
| `TLS_CERT`, `TLS_KEY` | empty | Certificate files for HTTPS |
| `COOKIE_SECURE` | empty | Set to `true` behind an HTTPS proxy |

## Set up

1. Under Scoring settings, choose yards or metres and compare the steps with the standard in your contract.
2. Under Defect types, add the common types and your own.
3. Under Limits, enter the figures of your contracts, with their source.
4. Add a delivery and its rolls, and draw the sample.
5. Create a user with the role Fabric inspector for everybody who inspects.

## Rules and formulas

- Points of a defect with the first settings: up to 76 mm (3 in) 1, up to 152 mm (6 in) 2, up to 229 mm (9 in) 3,
  longer 4. Holes: opening up to 25 mm (1 in) 2, larger 4. All steps are settings.
- A running defect counts 4 points in every yard or metre that it touches.
- The points of a roll are the sum over its yards or metres, each with 4 points at most. Yards and metres are
  counted from the start of the roll.
- Result = points × 100 ÷ (length × width), in yards for 100 yd² and in metres for 100 m². In yards and inches
  this is points × 3600 ÷ (width in inches × length in yards).
- Example: 30 points on 100 yd × 60 in give 30 × 3600 ÷ 6000 = 18 points per 100 yd². 27 points on 120 m × 1.50 m
  give 27 × 100 ÷ 180 = 15 points per 100 m².
- Width = average of the measured usable widths. The narrowest one is compared with the ordered width.
- Missing length = (ticket − measured) ÷ ticket × 100.
- Average of a delivery = all points ÷ all inspected area, so long rolls count more than short ones.
- Rolls to inspect = rolls × percentage, rounded up, at least one. The sample is drawn at random.
- A delivery is within the limits when the average is not above its limit and no inspected roll is rejected.
- A repeat is reported from four defects of a type on, when three quarters of their distances lie within 5% of
  the middle one. A line is reported when three quarters lie within 1 cm of the middle distance from the edge.
- Limits and scoring steps are copied into a delivery. Changing them later does not change its results.

<!-- pages -->
## Pages

| Page | Address | Lowest role |
|---|---|---|
| Dashboard | `/dashboard` | Viewer |
| Deliveries | `/deliveries` | Viewer |
| Rolls | `/rolls` | Viewer |
| Reports | `/reports` | Viewer |
| Limits | `/limits` | Viewer |
| Defect types | `/types` | Viewer |
| Scoring settings | `/settings` | Quality manager |
| Users | `/admin/users` | Administrator |
| API tokens | `/admin/tokens` | Administrator |
| Audit trail | `/admin/audit` | Administrator |
| Download backup | `/admin/backup` | Administrator |
| Public start page | `/` | none |
| Health check | `/healthz` | none |
<!-- /pages -->

## Roles

| Role | Can do |
| --- | --- |
| Viewer | Read everything, print, export |
| Fabric inspector | Also add rolls, draw samples, inspect rolls and record defects |
| Quality manager | Also manage deliveries, limits, defect types and settings, decide, open inspections again |
| Administrator | Also manage users, API tokens, the audit trail and backups |

## API

An administrator creates tokens under "API tokens". A Fabric inspector token can send defects of a roll whose
inspection was started.

    curl -H "Authorization: Bearer TOKEN" "http://127.0.0.1:8153/api/v1/rolls?state=running"

    curl -X POST http://127.0.0.1:8153/api/v1/rolls/12/defects -H "Authorization: Bearer TOKEN" \
      -d '{"type":"HOLE","at_m":3.2,"from_left_cm":40,"size_mm":30,"ref":"cam1-0007"}'

    curl -H "Authorization: Bearer TOKEN" http://127.0.0.1:8153/api/v1/rolls/12
    curl -H "Authorization: Bearer TOKEN" "http://127.0.0.1:8153/api/v1/deliveries?state=all"

`type` is the code of the defect type. Send `until_m` for a running defect, and leave `from_left_cm` out when it was
not measured. The answer is 201 with the points, 200 when the same `ref` was recorded before, and 422 with an
`error` text when something is wrong.

<!-- endpoints -->
### All API endpoints

| Method | Address | Lowest role |
|---|---|---|
| GET | `/api/v1/deliveries` | Viewer |
| GET | `/api/v1/rolls` | Viewer |
| GET | `/api/v1/rolls/{id}` | Viewer |
| POST | `/api/v1/rolls/{id}/defects` | Fabric inspector |
<!-- /endpoints -->

## Limits

- The program counts and compares. It does not find defects and does not control the inspection machine.
- It is not certified against a standard. Check the steps in the settings against the edition of the four-point
  standard that your contract names, for example ASTM D5430, and take the accepted points from the contract.
- Positions are entered in metres, widths in centimetres and sizes in millimetres, also when points are counted
  per yard. Packing lists can be in yards.
- Only the four-point system. The ten-point system and others are not included.
- The hints about repeats and lines are simple arithmetic. They can be wrong and do not replace a look at the machine.
- No tests of weight, shrinkage, colour fastness or strength, no measured colour values and no photos.
- It does not keep a fabric stock or storage places.
- User names of inspectors stay in the rolls and in the audit trail.
- One server process per data folder. The records are held in memory.

<!-- zenvosoft -->
## Data and security

- Data is stored in the data folder. Every change is written to disk before it is confirmed, and replayed after a crash.
- Passwords are stored as salted PBKDF2-SHA256 hashes with 600,000 rounds. API tokens are stored as hashes only.
- Sign-in is blocked for a few minutes after repeated wrong passwords, and sessions end after 12 hours.
- Forms are protected against cross-site requests, and pages are sent with a content security policy.
- The server listens on this computer only until you change `ADDR`. Turn on HTTPS before you use it over a network.
- To restore the records, save the backup as `snapshot.json` in an empty data folder and start the application. Files that the application keeps outside its records, where it has any, must be copied separately.

## Project layout

    main.go                 settings and start
    internal/domain/        records, business rules and calculations
    internal/handlers/      pages, forms, CSV exports and JSON API
    internal/platform/      storage, sign-in, audit trail and web server
    ui/templates/           HTML pages
    ui/static/              styles

Build one program file with `go build -trimpath -o bin/ .`

## About Zenvosoft

[Zenvosoft](https://www.zenvosoft.com) provides engineering and technology services for small and medium
businesses, with 20+ years of experience in software, automation and IT projects. We start with the work
your team does today, agree on a measurable result, and hand over code and documentation your team can maintain.

**What we do**

- [AI engineering](https://www.zenvosoft.com/services/ai-solutions)
- [Factory automation](https://www.zenvosoft.com/services/factory-automation)
- [Custom software](https://www.zenvosoft.com/services/custom-software-development)
- [Business automation](https://www.zenvosoft.com/services/business-process-automation)
- [Cloud and DevOps](https://www.zenvosoft.com/services/cloud-devops)
- [Data and analytics](https://www.zenvosoft.com/services/data-engineering-analytics)
- [Managed IT and security](https://www.zenvosoft.com/services/managed-it-cybersecurity)
- [Digital platforms](https://www.zenvosoft.com/services/commerce-digital-platforms)
- [SEO, technical SEO and AEO](https://www.zenvosoft.com/services/seo-technical-seo-aeo)

## Contact

Do you want this application adapted to your site, connected to your machines or ERP, or installed for you?

- Contact page: https://www.zenvosoft.com/contact
- Email: [hello@zenvosoft.com](mailto:hello@zenvosoft.com)
- Website: https://www.zenvosoft.com

## Contributors

Designed, written and maintained by **Zenvosoft**.

Copyright 2026 Zenvosoft.
<!-- /zenvosoft -->
