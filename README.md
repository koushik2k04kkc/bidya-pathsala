# বিদ্যা পাঠশালা

<p align="center">
  <img src="web/static/img/logo.png" alt="বিদ্যা পাঠশালা Logo" width="140" />
</p>

A full-stack school management platform built with Go, Gin, GORM, and PostgreSQL.

![Go Version](https://img.shields.io/badge/Go-1.23-00ADD8?style=flat-square&logo=go)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-15%2B-336791?style=flat-square&logo=postgresql)
![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)
![Live Demo](https://img.shields.io/badge/Demo-Online-brightgreen?style=flat-square)

---

## Live Demo

- **URL:** [https://bidya-pathsala-1.onrender.com](https://bidya-pathsala-1.onrender.com)
- **Hosting Note:** Hosted on Render free tier. If the service has been idle, the first request may take approximately 30 seconds to wake up.

### Demo Accounts (Evaluation Only)

Demo accounts below are created by `cmd/seed-school` for evaluation purposes only.

| Role | Email | Password |
| --- | --- | --- |
| Admin (`admin`) | `admin@bidyapathsala.com` | `Admin123456!` |
| Teacher (`teacher`) | `teacher1@bidyapathsala.com` | `Teacher@123` |
| Student (`student`) | `student1001@bidyapathsala.com` | `Student@123` |
| Gate Staff (`gate_staff`) | `gate1@vidyapathsala.edu.bd` | `Gate@123` |

---

## Overview

Bidya Pathsala centralizes daily academic, administrative, and campus operations for K-10 schools in a single web application. It replaces fragmented spreadsheets and paper workflows with automated 5.0-scale GPA calculation, QR-based gate attendance, exam hall seating allocation, fee billing with digital receipts, and verifiable PDF documents. The platform serves four authenticated roles—administrators, teachers, students, and gate staff—while keeping parents informed through automated low-attendance and overdue-fee alerts.

---

## Screenshots

Screenshots are stored under [`docs/screenshots/`](docs/screenshots/README.md).

| Module | Preview |
| --- | --- |
| Dashboard | ![Dashboard](docs/screenshots/dashboard.png) |
| AI Assistant | ![AI Assistant](docs/screenshots/ai-assistant.png) |
| Gate Scanner | ![Gate Scanner](docs/screenshots/gate_scanner.png) |
| Seating Plan | ![Seating Plan](docs/screenshots/seating-plan.png) |
| Fee Payment | ![Fee Payment](docs/screenshots/fee-payment.png) |
| Transcript | ![Transcript](docs/screenshots/transcript.png) |

---

## Team and Contributions

| Name | Registration No. |
| --- | --- |
| Koushik Kumar Chakraborty | 2023331042 |
| Badhon Das | 2023331068 |

### Koushik Kumar Chakraborty (2023331042)

| Module | Description | Status |
| --- | --- | --- |
| Gate QR Scanner | HMAC-signed student QR check-in scanner with late thresholds and cooldown protection. | Implemented |
| ID Cards | Single and batch printable PDF student ID cards with embedded QR tokens. | Implemented |
| Visitor Pass | Time-bound `VPVIS1:` QR visitor passes with A6 PDF export and overstay tracking. | Implemented |
| AI Assistant | Role-scoped assistant with OpenAI tool-calling, image vision, document parsing, and fallback mode. | Implemented |
| Transcript and Certificate PDF | Official PDF transcripts, testimonials, and bonafide certificates with SHA256 verification. | Implemented |
| Fee Management | Tuition fee structures, invoice generation, simulated online checkout, cash receipts, and PDF export. | Implemented |
| Peer Tutor | Same-class peer tutor opt-in, request workflow, and class-wise `#1 <-> #N` rank pairing PDF export. | Implemented |
| Exam Seating Plan | Multi-hall exam seating allocation with roll shuffling, grid view, CSV export, and print PDF. | Implemented |
| Grade Forecaster | Baseline GPA forecast, what-if score simulator across all exam types, and target GPA calculator. | Implemented |
| Parent Alerts | Scheduled and on-demand low-attendance and overdue-fee notifications via email, SMS, or log. | Implemented |
| Feedback Box | Unlinkable anonymous feedback submission, HMAC rate-limiting, admin moderation, and dual-view demo. | Implemented |
| Exams and Results | Exam creation, subject marks entry, and automated 5.0-scale GPA calculation. | Implemented |
| Homework and Assignments | Dual-view assignment tracker with image uploads, student submissions, and teacher grading. | Implemented |
| Yearly Report | Multi-section annual executive summary with interactive charts and A4 PDF export. | Implemented |
| Database Backup | Scheduled and manual `pg_dump` and uploads archives with SHA256 verification and retention cleanup. | Implemented |
| Merit List and Result Analytics | Class/section rankings with tie flags, PDF/CSV export, pass rates, and subject difficulty charts. | Implemented |
| Student and Teacher Directory | CRUD management, class/section enrollment, and teacher subject assignments. | Implemented |

### Badhon Das (2023331068)

| Module | Description | Status |
| --- | --- | --- |
| Face Verification with Location and Wi-Fi | Face registration and check-in verified against campus location and Wi-Fi checkpoint metadata. | Implemented |
| Attendance Margin Calculator | Live 75% attendance eligibility tracking and classes needed or safely missable calculation. | Implemented |
| Smart Canteen | Digital canteen ordering, due payments, daily spending limits, and student PIN security. | Implemented |
| Doubt Board / Doubt Desk | Student doubt posting with similarity matching and teacher reply/resolution workflow. | Implemented |
| Question Vault | Past exam papers and suggestion archive with approval controls and AI-generated study hints. | Implemented |
| Smart Library and My Library | Book catalog, issuing, return requests, reservations, renewals, lost-book handling, and fines. | Implemented |
| Academic Calendar | Unified schedule for exams, holidays, and school events with `.ics` calendar export. | Implemented |
| Smart Proxy | Automated substitute teacher assignment for absent faculty with accept/decline notifications. | Implemented |
| Clubs and Events | Club directory, join requests, event RSVPs, achievements, and member polls. | Implemented |
| Notice Board | Official school announcements with pinning, role targeting, and read receipts. | Implemented |
| Lost and Found | Item reporting, claim submission, admin review, return tracking, and match suggestions. | Implemented |
| Study and Exam Tracker | Exam goal setup, syllabus topic tracking, and study session logging forms. | Implemented |

### Shared Foundation

Project initialization, JWT authentication, role-based middleware, PostgreSQL/GORM database connection and model registry, shared base layout, dashboard shell, and navigation were built collaboratively by both contributors.

### Collaboration

Development followed a parallel feature-branch workflow with isolated model, service, handler, route, and template files per feature, using GORM's self-registering model registry in [`internal/database/`](internal/database) to minimize merge conflicts.

---

## Features

### Core and Administration

| Feature | Description | Main Route | Owner |
| --- | --- | --- | --- |
| Authentication and RBAC | JWT login with `admin`, `teacher`, `student`, and `gate_staff` access control. | `/login` | Shared |
| Dashboard | Role-aware overview with KPI cards, highlighted core features, and bilingual UI toggle. | `/dashboard` | Shared |
| Student Directory | Student enrollment, class/section placement, guardian contacts, and soft-delete CRUD. | `/students` | Koushik Kumar Chakraborty |
| Teacher Directory | Faculty profiles, qualifications, and class-subject assignment management. | `/teachers` | Koushik Kumar Chakraborty |

### Academics and Examinations

| Feature | Description | Main Route | Owner |
| --- | --- | --- | --- |
| Exams and Results | Exam creation, marks entry, and 5.0-scale GPA calculation. | `/results` | Koushik Kumar Chakraborty |
| Merit List | Automated class/section rankings with tie flags, publish toggle, and CSV/PDF export. | `/merit` | Koushik Kumar Chakraborty |
| Result Analytics | Pass rates, grade distribution, subject difficulty, and section trends with 60s caching. | `/analytics` | Koushik Kumar Chakraborty |
| Grade Forecaster | What-if score simulator across all exam types and target GPA calculator. | `/forecast` | Koushik Kumar Chakraborty |
| Exam Seating Plan | Multi-hall roll shuffling, visual seat grid, CSV export, and printable door/attendance sheets. | `/seating` | Koushik Kumar Chakraborty |
| Transcripts and Certificates | Official PDF transcripts, testimonials, and bonafide certificates with public QR verification. | `/transcripts` | Koushik Kumar Chakraborty |
| Homework and Assignments | Dual-view assignment management with image uploads, submissions, and grading. | `/homework` | Koushik Kumar Chakraborty |
| Peer Tutor | Opt-in same-class mentoring requests and class-wise `#1 <-> #N` rank pairing PDF export. | `/peer-tutor` | Koushik Kumar Chakraborty |
| Question Vault | Filterable past question papers and suggestions with approval and AI hint generation. | `/question-bank` | Badhon Das |
| Doubt Board / Doubt Desk | Student Q&A with similarity detection and teacher resolution desk. | `/doubt` | Badhon Das |
| Academic Calendar | School exams, holidays, and events schedule with `.ics` export. | `/calendar` | Badhon Das |
| Smart Proxy | Automated substitute teacher matching and notification workflow. | `/proxy` | Badhon Das |
| Study and Exam Tracker | Exam goal setup, syllabus topic tracking, and study session logging forms. | `/study-tracker` | Badhon Das |

### Attendance and Gate

| Feature | Description | Main Route | Owner |
| --- | --- | --- | --- |
| Gate QR Scanner | Instant student arrival logging using HMAC-signed QR tokens and late cutoffs. | `/gate` | Koushik Kumar Chakraborty |
| ID Cards | Printable single and batch student QR ID cards in PDF format. | `/gate/cards` | Koushik Kumar Chakraborty |
| Visitor Pass | `VPVIS1:` QR visitor passes with check-in/out scanning, A6 PDF, and overstay alerts. | `/visitors` | Koushik Kumar Chakraborty |
| Face Verification Attendance | Student face registration and check-in with location and Wi-Fi verification. | `/margin` | Badhon Das |
| Attendance Margin Calculator | Real-time 75% eligibility tracking and classes-to-attend or safe-miss counts. | `/margin` | Badhon Das |

### Campus Life

| Feature | Description | Main Route | Owner |
| --- | --- | --- | --- |
| Smart Library and My Library | Book inventory, issue/return workflow, reservations, renewals, and fine payments. | `/library` | Badhon Das |
| Smart Canteen | Cashless canteen checkout, balance/due settlement, daily limits, and PIN protection. | `/canteen` | Badhon Das |
| Notice Board | Official announcements with pinning and read receipts. | `/notices` | Badhon Das |
| Lost and Found | Lost/found item reporting, claim reviews, and match suggestions. | `/lost-found` | Badhon Das |
| Clubs and Events | Extracurricular clubs, memberships, event RSVPs, achievements, and polls. | `/clubs` | Badhon Das |

### Engagement and AI

| Feature | Description | Main Route | Owner |
| --- | --- | --- | --- |
| AI Assistant | Role-scoped assistant with OpenAI tool-calling, image vision, and document Q&A. | `/assistant` | Koushik Kumar Chakraborty |
| Anonymous Feedback Box | Unlinkable anonymous feedback with HMAC throttling, moderation, and side-by-side demo view. | `/feedback` | Koushik Kumar Chakraborty |

### Operations

| Feature | Description | Main Route | Owner |
| --- | --- | --- | --- |
| Fee Management | Fee structures, monthly invoice generation, simulated payment gateway, and QR receipts. | `/fees` | Koushik Kumar Chakraborty |
| Parent Alerts | Automated email/SMS/log alerts for low attendance and overdue fees. | `/alerts` | Koushik Kumar Chakraborty |
| Activity Backups | Scheduled and on-demand `pg_dump` and uploads archives with SHA256 checks. | `/backups` | Koushik Kumar Chakraborty |
| Yearly School Report | Annual multi-domain analytics summary with charts and A4 PDF export. | `/yearly-report` | Koushik Kumar Chakraborty |

---

## Planned / In Progress

All features assigned in the team roster are implemented in the codebase. Planned follow-up enhancements are tracked in the [Roadmap](#roadmap) section.

---

## Tech Stack

| Layer | Technology |
| --- | --- |
| Language | Go 1.23 (`go 1.23` in [`go.mod`](go.mod)) |
| Web Framework | Gin (`github.com/gin-gonic/gin v1.10.1`) |
| Database | PostgreSQL (via `pgx/v5`) |
| ORM | GORM (`gorm.io/gorm v1.25.12`) |
| Authentication | JWT (`golang-jwt/jwt/v5 v5.3.1`), bcrypt (`golang.org/x/crypto`) |
| PDF and QR | `github.com/go-pdf/fpdf v0.9.0`, `github.com/skip2/go-qrcode` |
| Scheduling | `github.com/robfig/cron/v3 v3.0.1` |
| Frontend | Go HTML templates, CSS3, Vanilla ES6 JavaScript, Chart.js |
| Configuration | `github.com/joho/godotenv v1.5.1` |

---

## System Architecture

Bidya Pathsala follows a modular, layered monolithic architecture built on Go and Gin. HTTP requests pass through centralized JWT and RBAC middleware before reaching domain-specific handlers, stateless service modules, and a self-registering GORM data layer backed by PostgreSQL. Background cron workers run alongside the HTTP server for parent alerts, automated backups, payment session expiry, and feedback throttle cleanup.

```mermaid
flowchart TB
    subgraph Client["Client Layer (Browser)"]
        UI["Go HTML Templates + Vanilla JS + Chart.js"]
        I18N["EN / BN i18n + Theme Engine"]
    end

    subgraph Security["Routing & Security Layer"]
        Router["Gin Router (internal/routes)"]
        AuthMW["AuthRequired (JWT Cookie / Bearer)"]
        RoleMW["RequireRole (admin, teacher, student, gate_staff)"]
    end

    subgraph App["Domain Layer (Handlers & Services)"]
        Acad["Academics: Results, Merit, Analytics, Forecast, Seating, Homework, Peer Tutor"]
        Gate["Attendance & Gate: QR Scanner, ID Cards, Visitor Pass, Face & Margin"]
        Fin["Finance & Ops: Fees, Sim Payment, PDF Receipts, Yearly Report, Backups"]
        Campus["Campus & AI: Library, Canteen, Notices, Lost & Found, Clubs, Feedback, AI Chat"]
    end

    subgraph Jobs["Background Schedulers (cron/v3)"]
        AlertCron["Parent Alert Engine"]
        BackupCron["Automated pg_dump & Uploads Backup"]
        CleanupCron["Fee Session & Feedback Token Purge"]
    end

    subgraph Infra["Data & External Integrations"]
        Models["GORM Self-Registering Models (internal/models)"]
        PG[("PostgreSQL Database")]
        Disk["Local Storage (uploads/, backups/)"]
        Ext["External Services (OpenAI Vision/LLM, Gemini, SMTP/SMS)"]
    end

    UI --> Router
    I18N --> UI
    Router --> AuthMW --> RoleMW
    RoleMW --> Acad
    RoleMW --> Gate
    RoleMW --> Fin
    RoleMW --> Campus

    Acad --> Models
    Gate --> Models
    Fin --> Models
    Campus --> Models
    Models --> PG

    Fin --> Disk
    Campus --> Disk
    Campus --> Ext
    Acad --> Ext

    AlertCron --> Models
    AlertCron --> Ext
    BackupCron --> PG
    BackupCron --> Disk
    CleanupCron --> Models
```

### Layer Responsibilities

| Layer | Package | Responsibility |
| --- | --- | --- |
| Entrypoint & CLI | [`cmd/server`](cmd/server) | Parses `-migrate` and `-seed` flags, loads config, wires Gin routes, and handles graceful shutdown. |
| Configuration | [`internal/config`](internal/config) | Loads `.env` and validates required secrets (`DATABASE_URL`, `JWT_SECRET`, `PORT`). |
| Database Registry | [`internal/database`](internal/database) | Connects to PostgreSQL via `pgx/v5` and auto-migrates models registered via `init()`. |
| Middleware | [`internal/middleware`](internal/middleware) | Validates HS256 JWTs (`Authorization` header or `bp_token` cookie) and enforces `RequireRole`. |
| Routes | [`internal/routes`](internal/routes) | Registers public, authenticated, and role-restricted route groups per module. |
| Handlers | [`internal/handlers`](internal/handlers) | Binds HTTP payloads/queries, checks ownership, and returns JSON, HTML, CSV, or PDF responses. |
| Services | [`internal/services`](internal/services) | Implements business rules, GPA math, HMAC QR tokens, `fpdf` PDF generation, and cron jobs. |
| Models & Utils | [`internal/models`](internal/models), [`internal/utils`](internal/utils) | Defines GORM entities, bcrypt password hashing, JWT signing, and 5.0-scale grade helpers. |

### Repository Structure

```text
bidya-pathsala/
├── cmd/
│   ├── server/              # Application entrypoint (-migrate, -seed flags, HTTP server)
│   └── seed-*/              # 16 domain-specific CLI seeders (school, gate, fees, etc.)
├── docs/
│   ├── API.md               # Complete HTTP endpoint reference
│   └── screenshots/         # Screenshot placeholder guide and assets
├── internal/
│   ├── config/              # Core environment loader (.env via godotenv)
│   ├── database/            # PostgreSQL connection and self-registering model registry
│   ├── handlers/            # HTTP request parsing, role context, response formatting
│   ├── middleware/          # AuthRequired (JWT) and RequireRole RBAC enforcement
│   ├── models/              # GORM schema structs and auto-registration init hooks
│   ├── routes/              # Modular route registration and static/template wiring
│   ├── services/            # Domain logic, schedulers, PDF/QR generation, tests
│   └── utils/               # Password hashing, JWT helpers, 5.0-scale grade calculator
├── web/
│   ├── static/              # Module CSS, Vanilla JS clients, images, EN/BN i18n
│   └── templates/           # Shared layout shell and module HTML templates
├── .env.example             # Sample environment configuration
├── go.mod                   # Go 1.23 module definition and dependencies
├── LICENSE                  # MIT License
└── README.md                # Project documentation
```

### How a Request Flows

Example: Gate QR Check-In (`POST /api/attendance/scan`):

1. **Router:** [`internal/routes/gate.go`](internal/routes/gate.go) matches `POST /api/attendance/scan` inside the authenticated `/api` group.
2. **Middleware:** `AuthRequired` validates the JWT (`Authorization` header or `bp_token` cookie) and `RequireRole("admin", "gate_staff")` verifies staff authorization.
3. **Handler:** [`GateHandler.ScanAttendance`](internal/handlers/gate.go) binds the JSON payload (`qr_token`) and extracts the scanner's `user_id`.
4. **Service:** [`GateService.ScanAttendance`](internal/services/gate.go) verifies the HMAC-SHA256 QR signature, checks cooldown windows and late-arrival cutoffs (`GATE_LATE_AFTER`), and records the attendance entry.
5. **Database:** GORM persists the attendance row in PostgreSQL and returns a structured JSON arrival status to the browser.

---

## Roles and Permissions

Role checks are enforced server-side using `middleware.RequireRole(...)` and handler-level ownership guards.

| Module | `admin` | `teacher` | `student` | `gate_staff` | Public |
| --- | --- | --- | --- | --- | --- |
| Auth & Dashboard | Full | Full | Full | Full | Login / Health |
| Students Directory | CRUD | Read / List | Own Profile | Denied | Denied |
| Teachers Directory | CRUD & Assign | Read / List | Read / List | Denied | Denied |
| Exams & Results | CRUD | Create / Upsert | Read Own / Summary | Denied | Denied |
| Merit List | Publish & Read | Read & Export | Own Rank | Denied | Denied |
| Result Analytics | Read & Export | Read & Export | Denied | Denied | Denied |
| Grade Forecaster | Simulate Any | Simulate Any | Simulate Own | Denied | Denied |
| Exam Seating Plan | Full & Publish | Read Plan | Own Seat | Denied | Denied |
| Transcripts & Certificates | Issue & Revoke | Denied | Own Transcript | Denied | QR Verify (`/verify/:cert_number`) |
| Fee Management & Receipts | Structures & Cash | Denied | Own Fees & Pay | Denied | Sim Pay & Receipt Verify |
| Gate QR & ID Cards | Full & Cards | Denied | Own QR / Card | Scan & Today | Denied |
| Visitor Gate Pass | Full & CSV | Denied | Denied | Issue & Scan | Denied |
| Attendance Margin & Face | Mark & Verify | Mark & Verify | Own Margin & Face | Denied | Denied |
| Homework & Assignments | Full & Grade | Full & Grade | List & Submit | Denied | Denied |
| Peer Tutor | Stats & Rank Pairs | Stats & Rank Pairs | Opt-in & Requests | Denied | Denied |
| Anonymous Feedback Box | Moderate & Stats | Summary & Demo | Submit & Responses | Denied | Denied |
| AI Assistant | Full | Full | Full | Denied | Denied |
| Parent Alerts | Full & Trigger | Denied | Denied | Denied | Denied |
| Activity Backups | Full & Download | Denied | Denied | Denied | Denied |
| Yearly School Report | Full & PDF | Denied | Denied | Denied | Denied |

Note: Campus Life modules (`/library`, `/canteen`, `/notices`, `/lost-found`, `/clubs`, `/doubt`, `/question-bank`, `/proxy`, `/calendar`) authenticate via JWT cookie/header inside their route groups and handlers.

---

## Getting Started

### Prerequisites

- **Go:** 1.23 or newer (per [`go.mod`](go.mod))
- **PostgreSQL:** 15 or newer
- **pg_dump:** Optional, required only for on-demand/scheduled database backups

### Local Setup

1. Clone the repository:

```bash
git clone <repository-url>
cd bidya-pathsala
```

2. Create `.env` from `.env.example` and update database credentials and secrets:

```bash
cp .env.example .env
```

3. Create the PostgreSQL database:

```bash
createdb bidya_pathsala
```

4. Run database migrations:

```bash
go run ./cmd/server -migrate
```

5. Seed the initial administrator account:

```bash
go run ./cmd/server -seed
```

6. Start the server:

```bash
go run ./cmd/server
```

7. Open [http://localhost:8080](http://localhost:8080) in your browser.

---

## Demo Data

The [`cmd/`](cmd) directory contains 16 standalone seeders. All seeders read `.env` configuration automatically.

| Seeder Command | What It Creates |
| --- | --- |
| `go run ./cmd/seed-school` | Core admins, gate staff, Classes 1-10 (Sections A & B), 8 teachers, 500 students, exams, results, attendance, fees, halls, calendar events, clubs, and question bank entries. Supports `-reset` flag. |
| `go run ./cmd/seed-gate` | Sample students, QR tokens, and gate attendance logs. |
| `go run ./cmd/seed-visitors` | 5 sample visitor gate passes across issued, inside, overstay, checked-out, and cancelled states. |
| `go run ./cmd/seed-fees` | Fee structures, student tuition invoices, and sample payments/receipts. |
| `go run ./cmd/seed-forecast` | Teacher and 3 students with multi-exam marks for GPA forecasting. |
| `go run ./cmd/seed-seating` | Exam halls, 75 students across Classes 8-10, and exam definitions. |
| `go run ./cmd/seed-transcript` | Students with varied academic records for transcript and certificate PDFs. |
| `go run ./cmd/seed-merit` | Class exam marks for merit ranking and tie-handling tests. |
| `go run ./cmd/seed-analytics` | Multi-section exam dataset for analytics charts. |
| `go run ./cmd/seed-peer` | Eligible peer tutors and tutoring request samples. |
| `go run ./cmd/seed-alerts` | Low-attendance and overdue-fee records for alert testing. |
| `go run ./cmd/seed-backups` | Sample backup metadata records. |
| `go run ./cmd/seed-yearly` | Cross-module academic year data for the Yearly School Report. |
| `go run ./cmd/seed-engage` | Sample attendance records for streak and badge evaluation. |
| `go run ./cmd/seed-feedback` | Anonymous feedback entries and published campus responses. |
| `go run ./cmd/seed-chatbot` | Sample records for AI Assistant tool queries. |

### Recommended Order

For a clean, complete demonstration environment, run the master seeder with `-reset`, followed by optional module seeders if needed:

```bash
go run ./cmd/server -migrate
go run ./cmd/seed-school -reset
```

---

## Environment Variables

Variables are loaded from `.env` or the process environment. Secrets are marked in the **Secret** column.

### Core Server, Database, and Auth

| Name | Required | Default | Secret | Description |
| --- | --- | --- | --- | --- |
| `PORT` | Optional | `8080` | No | HTTP server listen port. |
| `APP_ENV` | Optional | `development` | No | Set to `production` to enable Gin release mode. |
| `DATABASE_URL` | Required | - | Yes | PostgreSQL connection string. |
| `JWT_SECRET` | Required | - | Yes | Signing key for JWT authentication tokens. |
| `JWT_EXPIRY_HOURS` | Optional | `72` | No | JWT token lifetime in hours. |
| `ADMIN_EMAIL` | Optional | `admin@bidyapathsala.com` | No | Default seeded administrator email. |
| `ADMIN_PASSWORD` | Optional | `Admin123456!` | Yes | Default seeded administrator password. |

### Gate Check-In and Visitor Pass

| Name | Required | Default | Secret | Description |
| --- | --- | --- | --- | --- |
| `QR_SECRET` | Optional | Fallback to `JWT_SECRET` | Yes | HMAC-SHA256 secret for QR tokens. |
| `GATE_TZ` | Optional | `Asia/Dhaka` | No | Timezone used across gate, alerts, and schedulers. |
| `GATE_LATE_AFTER` | Optional | `09:00` | No | Cutoff time after which gate arrivals are marked late. |
| `SCAN_COOLDOWN_SECONDS` | Optional | `5` | No | Duplicate scan cooldown in seconds. |
| `GATE_HOURS_ENFORCED` | Optional | `false` | No | Enforces open/close gate window when `true`. |
| `GATE_OPEN_FROM` | Optional | `07:00` | No | Gate opening time (`HH:MM`). |
| `GATE_OPEN_UNTIL` | Optional | `18:00` | No | Gate closing time (`HH:MM`). |
| `QR_PREFIX` | Optional | `VP` | No | Prefix for student QR tokens. |
| `GATE_SCHOOL_NAME` | Optional | `Bidya Pathsala` | No | School name printed on gate ID cards. |
| `VISITOR_DEFAULT_VALID_HOURS` | Optional | `8` | No | Default visitor pass validity duration. |
| `VISITOR_MAX_STAY_HOURS` | Optional | `4` | No | Threshold after which active visitors are flagged overstay. |
| `VISITOR_SCAN_COOLDOWN_SECONDS` | Optional | `SCAN_COOLDOWN_SECONDS` | No | Cooldown for visitor pass scans. |

### Fees and Simulated Payments

| Name | Required | Default | Secret | Description |
| --- | --- | --- | --- | --- |
| `PAYMENT_MODE` | Optional | `simulated` | No | Payment mode (`simulated`). |
| `PAYMENT_SIM_OTP` | Optional | `123456` | Yes | Sandbox OTP accepted by `/pay/sim/:ref`. |
| `PAYMENT_SESSION_MINUTES` | Optional | `15` | No | Pending payment session timeout. |
| `ALLOW_PARTIAL_PAYMENT` | Optional | `false` | No | Enables partial invoice payments when `true`. |
| `PAYMENT_WEBHOOK_SECRET` | Optional | Fallback to `JWT_SECRET` | Yes | Secret for payment webhook/session verification. |
| `LATE_FINE_PER_DAY` | Optional | `0` | No | Daily overdue fine amount. |

### Transcripts, Merit, Analytics, Peer Tutor, Yearly Report

| Name | Required | Default | Secret | Description |
| --- | --- | --- | --- | --- |
| `SCHOOL_NAME` / `TRANSCRIPT_SCHOOL_NAME` | Optional | `Bidya Pathsala` | No | Institution name on PDFs and alerts. |
| `SCHOOL_ADDRESS` / `TRANSCRIPT_SCHOOL_ADDRESS` | Optional | `Zindabazar, Sylhet-3100, Bangladesh` | No | Address printed on transcripts and certificates. |
| `TRANSCRIPT_SCHOOL_PHONE` | Optional | `+880 1700-000000` | No | Phone printed on transcripts. |
| `SCHOOL_LOGO_PATH` / `TRANSCRIPT_SCHOOL_LOGO_PATH` | Optional | `web/static/img/logo.png` | No | Logo path embedded in PDFs. |
| `PRINCIPAL_NAME` / `TRANSCRIPT_PRINCIPAL_NAME` | Optional | `Headmaster / Principal` | No | Signatory name on official PDFs. |
| `PUBLIC_BASE_URL` | Optional | `https://bidya-pathsala-1.onrender.com` | No | Base URL embedded in verification QR codes (falls back to `RENDER_EXTERNAL_URL`). |
| `FAIL_MAKES_GPA_ZERO` | Optional | `true` | No | Sets overall GPA to `0.00` if any subject fails. |
| `MERIT_FAILED_EXCLUDED` | Optional | `true` | No | Excludes failed students from merit rank positions. |
| `MERIT_TOPPER_COUNT` | Optional | `3` | No | Number of top rankers highlighted. |
| `ANALYTICS_CACHE_TTL_SECONDS` | Optional | `60` | No | In-memory cache TTL for analytics endpoints. |
| `YEARLY_REPORT_CACHE_SECONDS` | Optional | `60` | No | In-memory cache TTL for yearly report endpoints. |
| `STRONG_PERCENT` / `PEER_STRONG_PERCENT` | Optional | `80` | No | Minimum subject average to qualify as a peer tutor. |
| `WEAK_PERCENT` / `PEER_WEAK_PERCENT` | Optional | `50` | No | Threshold used to suggest tutoring support. |
| `MIN_RESULTS_FOR_ELIGIBILITY` | Optional | `2` | No | Minimum exam results required for peer matching. |
| `MAX_PENDING_REQUESTS` | Optional | `3` | No | Maximum concurrent pending tutoring requests per student. |

### Parent Alerts, Backups, Feedback, AI Chatbot, Engagement

| Name | Required | Default | Secret | Description |
| --- | --- | --- | --- | --- |
| `ALERTS_ENABLED` | Optional | `true` | No | Enables scheduled parent alert checks. |
| `ALERTS_DRY_RUN` | Optional | `true` | No | Logs alerts without dispatching external messages when `true`. |
| `ATTENDANCE_THRESHOLD_PERCENT` | Optional | `75` | No | Low-attendance alert threshold. |
| `ATTENDANCE_WINDOW_DAYS` | Optional | `30` | No | Rolling window in days for attendance alert checks. |
| `MIN_SCHOOL_DAYS_FOR_ALERT` | Optional | `5` | No | Minimum recorded days before triggering attendance alerts. |
| `FEE_OVERDUE_GRACE_DAYS` | Optional | `0` | No | Grace period before overdue-fee alerts trigger. |
| `ALERT_MAX_ATTEMPTS` | Optional | `3` | No | Maximum retry attempts for failed alerts. |
| `ALERT_CRON` | Optional | `0 9 * * *` | No | Cron schedule for parent alert runs. |
| `ALERT_LANG` | Optional | `en` | No | Default alert message language (`en` or `bn`). |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_FROM` | Optional | - | No | SMTP relay settings for email alerts. |
| `SMTP_PASSWORD` | Optional | - | Yes | SMTP account password. |
| `SMS_PROVIDER` | Optional | `log` | No | SMS transport (`log` or webhook/provider). |
| `SMS_API_URL`, `SMS_SENDER_ID` | Optional | - | No | SMS gateway endpoint and sender ID. |
| `SMS_API_KEY` | Optional | - | Yes | SMS gateway API key. |
| `BACKUPS_ENABLED` | Optional | `true` | No | Enables scheduled backup cron job. |
| `BACKUP_DIR` | Optional | `backups` | No | Directory where backup archives are written. |
| `BACKUP_UPLOADS_DIR` | Optional | `uploads` | No | Uploads directory archived when `BACKUP_INCLUDE_UPLOADS=true`. |
| `BACKUP_RETENTION_DAYS` | Optional | `14` | No | Retention age for automated pruning. |
| `BACKUP_KEEP_MIN` | Optional | `3` | No | Minimum recent backups always retained. |
| `BACKUP_CRON` | Optional | `0 2 * * *` | No | Cron schedule for backups. |
| `BACKUP_INCLUDE_UPLOADS` | Optional | `true` | No | Includes uploaded files in backup archives. |
| `PG_DUMP_PATH` | Optional | `pg_dump` | No | Path to PostgreSQL `pg_dump` binary. |
| `BACKUP_MAX_RUN_SECONDS` | Optional | `300` | No | Timeout for backup execution. |
| `BACKUP_MIN_FREE_BYTES` | Optional | `104857600` | No | Minimum free disk space required before running backup. |
| `FEEDBACK_MIN_RESPONSES` | Optional | `5` | No | Minimum responses required before showing teacher comments. |
| `FEEDBACK_MAX_PER_DAY` | Optional | `5` | No | Daily anonymous submission cap per student. |
| `FEEDBACK_THROTTLE_SECRET` | Optional | Fallback to `JWT_SECRET` | Yes | HMAC secret for unlinkable rate-limit tokens. |
| `FEEDBACK_ABUSIVE_KEYWORDS`, `FEEDBACK_URGENT_KEYWORDS` | Optional | - | No | Extra comma-separated moderation keywords. |
| `CHATBOT_ENABLED` | Optional | `true` | No | Enables `/api/chat` endpoints. |
| `OPENAI_API_KEY` | Optional | - | Yes | Enables OpenAI LLM and Vision mode when set; otherwise uses rule-based fallback. |
| `CHATBOT_MODEL` | Optional | `gpt-4o-mini` | No | OpenAI model used by AI Assistant. |
| `CHATBOT_DAILY_LIMIT`, `CHATBOT_PER_MINUTE` | Optional | `30`, `6` | No | Per-user daily and per-minute chat rate limits. |
| `CHATBOT_MAX_INPUT_CHARS`, `CHATBOT_MAX_TOKENS` | Optional | `500`, `600` | No | Prompt length and completion token caps. |
| `CHATBOT_TIMEOUT_SECONDS`, `CHATBOT_MAX_TOOL_ROUNDS`, `CHATBOT_HISTORY_MESSAGES` | Optional | `20`, `4`, `10` | No | LLM HTTP timeout, tool-calling round limit, and history window. |
| `GEMINI_API_KEY` | Optional | - | Yes | Used by Question Vault AI hint generation when configured. |
| `ENGAGE_ENABLED`, `ENGAGE_CRON`, `SCHOOL_DAY_MIN_COVERAGE`, `STREAK_COUNTS_LATE`, `EARLY_BIRD_BEFORE` | Optional | `true`, `30 0 * * *`, `0.3`, `true`, `08:00` | No | Configuration for the Study Streaks and Badges scheduler. |

---

## API Overview

The complete endpoint reference is documented in [docs/API.md](docs/API.md). Below is a summary of key API groups:

| Method | Path | Roles | Description |
| --- | --- | --- | --- |
| `POST` | `/api/auth/login` | Public | Authenticate user and issue JWT. |
| `GET` | `/api/students`, `/api/teachers` | `admin`, `teacher` / All auth | List student and faculty directories. |
| `POST` | `/api/results`, `/api/results/exams` | `admin`, `teacher` | Manage exams and marks entry. |
| `GET` | `/api/merit`, `/api/merit/export.pdf` | `admin`, `teacher` | Compute and export merit rankings. |
| `GET` | `/api/analytics/overview`, `/api/analytics/subjects` | `admin`, `teacher` | Aggregate pass rates and subject difficulty. |
| `POST` | `/api/forecast/simulate` | Authenticated | Run what-if GPA forecast simulations. |
| `POST` | `/api/seating-plan`, `/api/seating-plan/:id/publish` | `admin` | Generate and publish exam seating plans. |
| `GET` | `/api/transcripts/:student_id`, `/verify/:cert_number` | Auth / Public | Export transcript PDF and verify QR hash. |
| `POST` | `/api/payments`, `/api/pay-sim/:ref/otp` | `student` / Public | Initiate and complete fee payment sessions. |
| `POST` | `/api/attendance/scan` | `admin`, `gate_staff` | Verify student QR token and log arrival. |
| `POST` | `/api/visitors/passes`, `/api/visitors/scan` | `admin`, `gate_staff` | Issue and scan `VPVIS1:` visitor passes. |
| `POST` | `/api/attendance/face/register`, `/api/attendance/face/checkin` | Authenticated | Register face data and verify check-in. |
| `POST` | `/api/homework`, `/api/homework/:id/submit` | Staff / All non-gate | Create assignments and submit homework. |
| `GET` | `/api/peer/rank-pairs`, `/api/peer/rank-pairs.pdf` | `admin`, `teacher` | Generate class-wise `#1 <-> #N` rank pairs. |
| `POST` | `/api/feedback` | `student`, `teacher`, `admin` | Submit unlinkable anonymous feedback. |
| `POST` | `/api/chat`, `/api/chat/parse-file` | `student`, `teacher`, `admin` | Chat with text, image vision, or documents. |
| `POST` | `/api/alerts/run`, `/api/backups` | `admin` | Trigger parent alert scan or database backup. |

---

## Security

- **Password Hashing:** User passwords are hashed with bcrypt via `golang.org/x/crypto/bcrypt`.
- **JWT and RBAC Middleware:** Protected `/api/*` routes require a signed HS256 JWT (`Authorization: Bearer` or `bp_token` cookie) validated by `AuthRequired`, with role checks enforced by `RequireRole`.
- **HMAC-Signed QR Tokens:** Student ID cards (`VP...`) and visitor passes (`VPVIS1:...`) use HMAC-SHA256 signatures (`QR_SECRET` with separate domain prefixes) to prevent token forgery.
- **Server-Side Payment Integrity:** Fee payment totals are computed server-side from database invoice balances rather than trusting client-supplied amounts, and sandbox OTP completion updates invoices idempotently inside a transaction.
- **Anonymous Feedback Design:** Feedback rows store only category, optional target ID, rating, text, and calendar date (`CreatedDay`), omitting user IDs, IP addresses, user agents, and exact timestamps; rate-limiting uses unlinkable HMAC tokens (`FEEDBACK_THROTTLE_SECRET`).
- **Path-Traversal-Safe Backups:** Backup download and delete handlers validate archive paths against the configured `BACKUP_DIR` base directory.
- **Rate Limiting and Cooldowns:** Gate scans, visitor scans, anonymous feedback submissions, and AI Assistant requests enforce per-user/per-token rate limits and cooldowns.
- **Environment-Only Secrets:** Credentials and signing keys (`DATABASE_URL`, `JWT_SECRET`, `QR_SECRET`, `OPENAI_API_KEY`, `SMTP_PASSWORD`, `SMS_API_KEY`) are loaded exclusively from environment variables.

---

## Testing

The repository includes 46 Go test files covering unit, service, handler, middleware, model, and route tests (`*_test.go` across `internal/config`, `internal/database`, `internal/handlers`, `internal/middleware`, `internal/models`, `internal/routes`, `internal/services`, and `internal/utils`).

Run all tests:

```bash
go test ./...
```

Run tests with the race detector:

```bash
go test -race ./...
```

Run tests for a specific module:

```bash
go test -race -count=1 ./internal/services/... ./internal/handlers/...
```

---

## Deployment

### Render Deployment

1. Create a PostgreSQL database on Render and copy its connection string (`DATABASE_URL`).
2. Create a Web Service connected to the repository:
   - **Build Command:** `go build -o server ./cmd/server`
   - **Start Command:** `./server`
3. Configure required environment variables in Render:
   - `APP_ENV=production`
   - `DATABASE_URL=<render-postgres-url>`
   - `JWT_SECRET=<strong-random-secret>`
   - `QR_SECRET=<strong-random-secret>`
   - `PUBLIC_BASE_URL=https://bidya-pathsala-1.onrender.com`
   - Optional: `OPENAI_API_KEY` for live AI Vision and LLM chat.
4. From the Render Shell, run migrations and seed demo data:

```bash
./server -migrate
go run ./cmd/seed-school -reset
```

### Known Limitations on Free Hosting

- **Service Sleep:** Free Render web services spin down after inactivity, causing an approximate 30-second cold start on the next request.
- **Ephemeral Disk:** Local filesystem writes under `uploads/` (homework images, question bank files, student photos) and `backups/` (`pg_dump` archives) are lost when the container restarts or redeploys.
- **Background Schedulers:** Cron jobs (parent alerts, automated backups, payment session cleanup, feedback token purge) do not execute while the container is asleep.

---

## Known Limitations

- **Simulated Payment Gateway:** Online tuition checkout (`/pay/sim/:ref`) is a sandbox wallet/OTP simulator (`PAYMENT_MODE=simulated`), not connected to a live payment processor.
- **Default Log-Only SMS:** `SMS_PROVIDER` defaults to `log` and `ALERTS_DRY_RUN` defaults to `true`, so alerts are logged unless SMTP/SMS credentials are configured.
- **AI Fallback Mode:** Without `OPENAI_API_KEY`, the AI Assistant operates in rule-based fallback mode without vision or LLM tool-calling; Question Vault AI hints similarly require `GEMINI_API_KEY`.
- **Backup Binary Dependency:** Database backups require `pg_dump` to be installed and reachable at `PG_DUMP_PATH`.

---

## Git Workflow

- Create one branch per feature from `main` (for example, `feat/exam-seating`, `fix/gate-cooldown`).
- Rebase on `main` before pushing feature branches, and open a pull request to merge into `main`.
- Follow Conventional Commits format:
  - `feat(scope): ...` for new features
  - `fix(scope): ...` for bug fixes
  - `docs(scope): ...` for documentation updates
  - `chore(scope): ...` for maintenance and configuration
  - `test(scope): ...` for test additions and updates

---

## Roadmap

- Persist uploaded media (homework images, student photos, question bank files) and backup archives to external object storage (S3-compatible) for stateless hosting.
- Integrate a live Bangladeshi payment gateway (SSLCommerz / bKash) behind the existing `PaymentGateway` interface.
- Add live SMS gateway provider integration and delivery webhook tracking for parent alerts.
- Consolidate or archive legacy `/study-tracker` and `/achievements` routes based on final curriculum scope.

---

## License and Acknowledgements

This project is licensed under the MIT License — see the [LICENSE](LICENSE) file for details.

Copyright (c) 2026 Koushik Kumar Chakraborty and Badhon Das.