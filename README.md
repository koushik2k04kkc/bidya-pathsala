# Bidya Pathsala

> A complete school management system built with Go.

**Bidya Pathsala** is a full-stack web application that simplifies the daily operations of a school — from student enrollment and attendance to exams, results, and fee management.

## Features

### Core (Foundation)

- [x] **Authentication & Roles** — JWT-based login with Admin, Teacher, Student, and Gate Staff roles
- [x] **Model Registry & Auto-Migration** — Self-registering models for zero-merge-conflict parallel development
- [x] **Dashboard Shell** — Responsive interface with overview cards and navigation for all modules
- [ ] **Student Management** — Enrollment, profiles, class/section assignment (`/api/students`)
- [ ] **Teacher Management** — Profiles and subject assignment (`/api/teachers`)
- [ ] **Exam & Result Management** — Marks entry, grade sheets, GPA calculation on 5.0 scale (`/api/results`)
- [x] **Fee Management & Receipts** — Monthly tuition billing, simulated online payment gateway, official PDF receipts, and public QR verification (`/fees`)

### Koushik's Modules

- [x] **Grade Forecaster (What-If GPA Simulator)** — Predict final GPA from current & expected marks; run what-if scenarios
- [x] **Exam Seating Plan Generator** — Auto hall allocation with shuffled roll numbers, printable seating charts
- [x] **Auto Transcript & Certificate Generator** — One-click official PDF transcripts, testimonials, and bonafide certificates with SHA256 snapshot hashing and digital QR verification
- [x] **Parent Alert Engine** — Automatic email/SMS to parents on low attendance (<75%) or overdue fees
- [x] **Smart Gate Check-In (QR Attendance)** — Students scan their ID-card QR at the gate; attendance auto-marked, parents get instant arrival alerts

### Smart Campus Suite

- [x] **Merit List & Rank Generator** — Automated class/section rankings, tie flags, subject-wise highest scorers, publish toggle, and PDF/CSV exports
- [x] **Result Analytics** — Pass rates, hardest-to-easiest subject difficulty, GPA & grade distributions, section comparison, and exam/session trends with 60s caching
- [x] **Peer Tutor Matching** — Privacy-first same-class peer tutoring with opt-in mentors, anonymous pending requests, and aggregate staff stats
- [x] **Visitor Gate Pass** — Domain-separated `VPVIS1:` QR visitor passes, masked IDs, A6 printable PDFs, cooldown-protected check-in/out scans, and overstay alerts
- [x] **Activity Backups** — Scheduled and on-demand gzipped `pg_dump` database backups and uploads zips with SHA256 verification and retention control
- [x] **Yearly School Report** — Multi-section annual executive report aggregating enrollment, attendance/QR arrivals, published academics, fees, alerts, and safety into interactive charts and downloadable A4 PDF

### Campus Plus Suite

- [x] **Study Streaks & Badges** — Attendance & exam streaks, 7 milestone badges, class opt-in leaderboard, and night scheduler (`/achievements`)
- [x] **Anonymous Feedback Box** — Unlinkable anonymous teacher/subject/facility feedback with HMAC throttling and admin moderation (`/feedback`)
- [x] **AI Chatbot Assistant** — Role-scoped campus assistant with tool-calling AI mode, zero-dependency rule-based fallback, and daily rate limits (`/assistant`)

### Badhon's Modules

- [ ] **Attendance Margin Calculator (Safe Bunk Tracker)** — Live calculation of classes needed to keep 75%, or safely missable classes
- [ ] **Unified Academic Calendar** — Assignments, class tests, and term finals in one calendar view
- [ ] **Smart Proxy Engine** — Auto-assign free teachers as substitutes and notify them when a teacher is absent
- [ ] **Clubs & Extracurricular Events Hub** — Club registration, member history, event feed sorted by date
- [ ] **Question Bank & Suggestion Vault** — Past exam papers (PDF/Image) filterable by subject, session, and exam type

## Tech Stack

| Layer | Technology |
| --- | --- |
| Backend | Go 1.22+ (Gin framework) |
| Database | PostgreSQL |
| ORM | GORM |
| Auth | JWT (`golang-jwt/jwt/v5`), bcrypt (`golang.org/x/crypto`) |
| Frontend | HTML5, CSS3, JavaScript (Vanilla ES6) |

## Project Structure

```text
bidya-pathsala/
├── cmd/
│   └── server/
│       └── main.go          # Application entry point, CLI flags, graceful shutdown
├── internal/
│   ├── config/              # Environment config loader with godotenv
│   ├── database/            # PostgreSQL connection & self-registering model registry
│   ├── models/              # Base data models (User, Class, Student, Result, etc.)
│   ├── handlers/            # HTTP handlers (Auth, etc.)
│   ├── middleware/          # JWT AuthRequired and RequireRole middleware
│   ├── services/            # Business logic (AuthService, etc.)
│   ├── routes/              # Modular route groups for all 14 features
│   └── utils/               # JWT helper, bcrypt password hashing, 5.0 grade calculator
├── web/
│   ├── static/              # Clean responsive CSS and auth JS client helper
│   │   ├── css/style.css
│   │   └── js/auth.js
│   └── templates/           # Shared layout, login page, and dashboard shell
│       ├── layout.html
│       ├── login.html
│       └── dashboard.html
├── .env.example             # Example environment variables
├── .gitignore
├── go.mod
└── README.md
```

## Getting Started

### Prerequisites

- **Go 1.22+**
- **PostgreSQL 14+**

### 1. Clone the repository

```bash
git clone https://github.com/koushik2k04kkc/bidya-pathsala.git
cd bidya-pathsala
```

### 2. Install dependencies

```bash
go mod download
```

### 3. Create PostgreSQL Database

Create the database in your local PostgreSQL instance:

```bash
createdb bidya_pathsala
# Or via psql:
# psql -U postgres -c "CREATE DATABASE bidya_pathsala;"
```

### 4. Configure environment

Copy the example environment file and customize values:

```bash
cp .env.example .env
```

Ensure `.env` contains your database connection string and secret keys:

```env
PORT=8080
APP_ENV=development
DATABASE_URL=postgres://postgres:postgres@localhost:5432/bidya_pathsala?sslmode=disable
JWT_SECRET=supersecretkey_change_in_production_bidyapathsala
JWT_EXPIRY_HOURS=72
ADMIN_EMAIL=admin@bidyapathsala.com
ADMIN_PASSWORD=Admin123456!
```

### 5. Run Database Migrations

Run database migrations to auto-create all tables:

```bash
go run cmd/server/main.go -migrate
```

### 6. Seed Default Administrator (Optional)

The application automatically seeds the default administrator on startup if none exists. You can also seed explicitly via CLI flag:

```bash
go run cmd/server/main.go -seed
```

Default credentials:
- **Email:** `admin@bidyapathsala.com`
- **Password:** `Admin123456!`

### 7. Start the Server

```bash
go run cmd/server/main.go
```

The server starts at `http://localhost:8080`:
- **Web UI:** `http://localhost:8080/login`
- **Dashboard:** `http://localhost:8080/dashboard`
- **Health Check:** `http://localhost:8080/health`

---

## Branching & Git Workflow

To support parallel development across 10+ modules by multiple developers without merge conflicts, adhere to the following workflow:

### Zero-Shared-File Architecture

- **Models:** Each feature adds its models in `internal/models/<feature>.go` and registers them via `database.RegisterModel(&MyModel{})` in `init()`. Never edit a shared migration file.
- **Routes:** Each feature owns its pre-wired route file in `internal/routes/<feature>.go`. The router group is already wired under `/api` with `AuthRequired()`. Never edit `internal/routes/routes.go`.
- **Services & Handlers:** Create separate feature files in `internal/services/<feature>.go` and `internal/handlers/<feature>.go`.

### Workflow Rules

1. **One branch per feature:**
   Branch off latest `main`:
   ```bash
   git checkout main
   git pull origin main
   git checkout -b feature/<module-name>
   ```

2. **Commit discipline:**
   Follow conventional commits:
   - `feat(<scope>): ...`
   - `fix(<scope>): ...`
   - `test(<scope>): ...`
   - `docs(<scope>): ...`

3. **Rebase before push:**
   Always rebase onto latest `origin/main` before opening a pull request:
   ```bash
   git fetch origin
   git rebase origin/main
   ```

4. **Pull Request (PR) to main:**
   Push your feature branch and open a PR targeting `main`.

5. **Pre-PR Verification Checklist:**
   ```bash
   go build ./...
   go vet ./...
   go test -v ./...
   ```

---

## API Overview (Planned)

| Method | Endpoint | Description |
| --- | --- | --- |
| POST | /api/auth/login | Login, returns JWT |
| GET | /api/auth/me | Authenticated user profile |
| GET | /api/students | List students |
| POST | /api/students | Enroll a student |
| GET | /api/results | Exam results |
| POST | /api/results | Submit marks |
| GET | /api/fees | Fee status & dues |
| GET | /api/forecast | Current GPA + subject breakdown + predicted GPA |
| POST | /api/forecast/simulate | Simulate what-if expected marks and GPA changes |
| GET | /api/forecast/target | Calculate minimum final exam marks needed for target GPA |
| GET | /api/forecast/students | Search students for picker (teacher/admin only, max 20) |
| GET | /api/exam-halls | List all exam halls (admin only) |
| POST | /api/exam-halls | Create exam hall with rows & columns (admin only) |
| PUT | /api/exam-halls/:id | Update exam hall dimensions/status (admin only) |
| DELETE | /api/exam-halls/:id | Delete exam hall (admin only) |
| GET | /api/seating-plan/lookups | Exams & classes options with student counts (admin only) |
| POST | /api/seating-plan | Generate seating plan with snake interleaving (admin only) |
| GET | /api/seating-plan?exam_id= | Find seating plan by exam (admin only) |
| GET | /api/seating-plan/:id | Full plan with hall seat grids (admin & teacher) |
| DELETE | /api/seating-plan/:id | Delete seating plan and seat assignments (admin only) |
| POST | /api/seating-plan/:id/publish | Publish plan to students (admin only) |
| GET | /api/seating-plan/mine?exam_id= | Student view of own assigned seat |
| GET | /api/seating-plan/:id/export.csv | Export seating arrangement to CSV (admin only) |
| GET | /api/alerts | List paginated alert logs with student details (admin only) |
| GET | /api/alerts/stats | Counts of alerts today and 30-day breakdown (admin only) |
| POST | /api/alerts/run | Manually trigger attendance & fee checks and deliveries (admin only) |
| GET | /api/alerts/settings | Read-only active thresholds, schedule, and providers (admin only) |
| POST | /api/alerts/resend/:id | Re-queue and deliver an alert (admin only) |
| GET | /api/transcripts/:student_id | Stream official academic transcript PDF (Admin or Student own) |
| GET | /api/transcripts/pdf | Stream authenticated student's own transcript PDF |
| GET | /api/transcripts/students | Search students for transcript picker (admin only, max 20) |
| GET | /api/transcripts/documents | Audit log of all issued documents with filters and pagination (admin only) |
| POST | /api/transcripts/revoke/:id | Revoke an issued document with official cancellation reason (admin only) |
| GET | /api/certificates/testimonial/:student_id | Issue and stream official testimonial certificate PDF (admin only) |
| GET | /api/certificates/bonafide/:student_id | Issue and stream official bonafide student certificate PDF (admin only) |
| GET | /api/verify/:cert_number | Public JSON endpoint to verify document authenticity & snapshot integrity (no auth) |
| GET | /verify/:cert_number | Public HTML verification status badge and certificate lookup (no auth) |
| GET | /transcripts | Web management UI for transcripts, certificates, and audit logs |
| POST | /api/attendance/scan | Scan student QR pass, auto-mark attendance, dispatch arrival alert (gate_staff & admin) |
| GET | /api/gate/today | Aggregate gate check-in metrics and student roster for today (gate_staff & admin) |
| GET | /api/gate/cards | Batch student ID cards PDF with 8 cards/A4 page (admin only) |
| GET | /api/gate/lookups | Class and section filter metadata for ID cards (admin only) |
| POST | /api/gate/qr/:student_id/regenerate | Invalidate previous card & bump QR version (admin only) |
| GET | /api/gate/qr/:student_id | Fetch student signed QR token or PNG (?format=png) (admin or student own) |
| GET | /api/gate/card/:student_id | Single student CR80 ID card PDF (admin or student own) |
| GET | /api/gate/photo/:student_id | Student photo file with traversal protection (gate_staff, admin, student own) |
| GET | /gate | Gate scanner web UI with camera and manual token input (gate_staff & admin) |
| GET | /gate/cards | Student ID card management, batch generation and QR download UI |
| GET | /api/attendance/margin | Safe bunk margin |
| POST | /api/proxy/assign | Assign substitute teacher |
| GET | /api/events | Club & event feed |
| GET | /api/question-bank | Past question papers |
| GET | /api/merit/lookups | Classes, sections, sessions, exam types (admin/teacher/student) |
| GET | /api/merit | Ranked merit list, failed list, incomplete list (admin/assigned teacher) |
| GET | /api/merit/toppers | Top rankers for class/session/exam (admin/assigned teacher) |
| GET | /api/merit/subject-highest | Subject-wise highest scorers with ties (admin/assigned teacher) |
| GET | /api/merit/mine | Authenticated student's own published rank (student only) |
| POST | /api/merit/publish | Publish merit list for students (admin only) |
| DELETE | /api/merit/publish | Unpublish merit list for students (admin only) |
| GET | /api/merit/export.csv | Download CSV merit sheet (admin/assigned teacher) |
| GET | /api/merit/export.pdf | Download A4 PDF merit sheet (admin/assigned teacher) |
| GET | /merit | Merit List & Rank Generator web UI |
| GET | /api/analytics/lookups | Classes, sections, sessions, exam types (admin/teacher) |
| GET | /api/analytics/overview | Pass/fail, avg GPA, avg %, highest/lowest total (admin/assigned teacher) |
| GET | /api/analytics/subjects | Subject stats ranked hardest to easiest (admin/assigned teacher) |
| GET | /api/analytics/distribution | GPA buckets & A+..F letter grade counts (admin/assigned teacher) |
| GET | /api/analytics/sections | Section comparison metrics (admin/assigned teacher) |
| GET | /api/analytics/trend | Exam progression (`class_test -> term -> final`) & previous session diff (admin/assigned teacher) |
| GET | /api/analytics/export.csv | Download CSV result analytics summary (admin/assigned teacher) |
| GET | /analytics | Result Analytics web UI |
| GET | /api/peer/me | Authenticated student's weak/eligible subjects & opt-in status |
| PUT | /api/peer/profile | Toggle peer tutor opt-in preference per subject (student) |
| GET | /api/peer/suggestions | Suggested same-class opt-in tutors without marks exposure (student) |
| GET | /api/peer/requests | List incoming or outgoing tutoring requests (requester hidden until accept) |
| POST | /api/peer/requests | Create a peer tutoring request (student) |
| POST | /api/peer/requests/:id/accept | Accept an incoming request (tutor student) |
| POST | /api/peer/requests/:id/decline | Decline an incoming request (tutor student) |
| POST | /api/peer/requests/:id/cancel | Cancel an outgoing pending request (requester student) |
| POST | /api/peer/requests/:id/complete | Mark an accepted tutoring session completed (student) |
| GET | /api/peer/stats | Anonymized aggregate tutoring stats (admin/teacher) |
| GET | /peer-tutor | Peer Tutor Matching web UI |
| POST | /api/visitors/passes | Issue a new visitor gate pass with masked ID (admin/gate_staff) |
| GET | /api/visitors/passes | List visitor passes with filters (admin/gate_staff) |
| GET | /api/visitors/passes/:id | Visitor pass details and audit scan logs (admin/gate_staff) |
| POST | /api/visitors/passes/:id/cancel | Cancel a visitor pass (admin/gate_staff) |
| POST | /api/visitors/passes/:id/regenerate | Bump pass version and invalidate previous QR (admin/gate_staff) |
| GET | /api/visitors/passes/:id/qr | Fetch visitor signed token or PNG (`?format=png`) (admin/gate_staff) |
| GET | /api/visitors/passes/:id/pdf | Download printable A6 visitor pass PDF (admin/gate_staff) |
| POST | /api/visitors/scan | Scan `VPVIS1:` QR pass for check-in/out with cooldown (admin/gate_staff) |
| GET | /api/visitors/today | Today's visitor metrics and recent scan logs (admin/gate_staff) |
| GET | /api/visitors/inside | Currently checked-in visitors with overstay flags (admin/gate_staff) |
| GET | /api/visitors/lookups | Host options and validity defaults (admin/gate_staff) |
| GET | /api/visitors/export.csv | Download CSV of visitor passes (admin only) |
| GET | /visitors | Visitor Gate Pass web UI |
| POST | /api/backups | Trigger manual database (`.sql.gz`) or uploads (`.zip`) backup (admin only) |
| GET | /api/backups | List backup archive records (admin only) |
| GET | /api/backups/status | Scheduler, disk free space, `pg_dump` availability, and last backup status (admin only) |
| POST | /api/backups/verify/:id | Recompute and verify archive SHA256 checksum (admin only) |
| GET | /api/backups/:id/download | Download verified backup archive safely inside `BACKUP_DIR` (admin only) |
| DELETE | /api/backups/:id | Delete archive file and backup record (admin only) |
| GET | /backups | Activity Backups management web UI |
| GET | /api/yearly-report/lookups | Distinct known academic sessions across modules (admin only) |
| GET | /api/yearly-report | Full yearly report snapshot JSON (`?session=&force=&report_id=`, 60s cache) (admin only) |
| GET | /api/yearly-report/history | Previously generated yearly report snapshots (admin only) |
| GET | /api/yearly-report/pdf | Downloadable A4 yearly school report PDF (`?session=&force=&report_id=`) (admin only) |
| GET | /yearly-report | Yearly School Report web UI |
| GET | /api/fees/mine | Student's own tuition invoices & outstanding dues (BDT ৳) (student) |
| POST | /api/payments | Initiate simulated online payment (`fee_ids`, `method`, 5/min/user limit) (student) |
| GET | /api/payments/:ref | Poll payment status and receipt number (owner student/admin) |
| GET | /api/payments/mine | Student's own payment attempts history (student) |
| GET | /api/receipts/mine | Student's issued payment receipts (student) |
| GET | /api/receipts/:number/pdf | Download official receipt PDF (`no-store`, QR verified) (owner student/admin) |
| GET | /verify-receipt/:number | Public non-auth receipt verification page |
| GET | /api/receipts/verify/:number | Public minimal JSON receipt status (`valid`/`void`/`not_found`, initials only) |
| GET | /pay/sim/:ref | Neutral isolated Demo Payment Gateway checkout UI |
| POST | /api/pay-sim/:ref/wallet | Submit BD mobile wallet (`01XXXXXXXXX`) in demo checkout |
| POST | /api/pay-sim/:ref/otp | Verify demo OTP in constant time and trigger signed callback |
| POST | /api/pay-sim/:ref/cancel | Cancel pending demo payment via signed callback |
| GET/PUT | /api/fee-structures | List or configure class monthly tuition fee templates (admin only) |
| POST | /api/fees/generate | Idempotently generate monthly fee invoices from class structure (admin only) |
| GET | /api/fees | List paginated fees with class/section/status/search filters (admin only) |
| POST | /api/payments/cash | Record desk cash payment and issue manual receipt (admin only) |
| POST | /api/receipts/:number/void | Void receipt with required reason and reverse fee balances (admin only) |
| GET | /api/fees/summary | Monthly billing, collection, and collection rate summary (admin only) |
| GET | /api/fees/export.csv | Download CSV export of fee ledger rows (admin only) |
| GET | /api/payments | List all online & cash payments with filters (admin only) |
| GET | /fees | Fee Management, Checkout & Receipts web UI |
| GET | /api/engage/me | Student's current/longest streak, 8-week calendar, badges & next progress (student) |
| GET | /api/engage/badges | Full badge catalog with student's earned flags (student/teacher/admin) |
| PUT | /api/engage/board-optin | Opt in or out of same-class streak leaderboard (student) |
| GET | /api/engage/board | Opt-in same-class streak leaderboard without marks or absences (student) |
| GET | /api/engage/overview | Aggregate streak/badge stats and weekly broken streaks (admin/assigned teacher) |
| POST | /api/engage/recalculate | Batch recalculate all students' streaks & badges (admin only) |
| GET | /achievements | Study Streaks & Badges web UI |
| GET | /api/feedback/lookups | Class-scoped teachers & subjects for student feedback submission (student) |
| POST | /api/feedback | Submit truly anonymous feedback (date-only, HMAC throttled 5/day & 1/teacher/week) (student) |
| GET | /api/feedback/responses | Public "You said, we did" published responses (student/teacher/admin) |
| GET | /api/feedback/teacher/summary | Own reviewed feedback count, average rating & monthly trend (teacher) |
| GET | /api/feedback/teacher/comments | Own shuffled month-only reviewed comments when >= `FEEDBACK_MIN_RESPONSES` (teacher) |
| GET | /api/feedback | Filtered admin moderation inbox ordered urgent-first (admin only) |
| PATCH | /api/feedback/:id | Moderate feedback status, flags, internal notes & publish responses (admin only) |
| GET | /api/feedback/stats | Aggregate feedback counts and per-teacher rating averages (admin only) |
| GET | /api/feedback/export.csv | Download CSV export of feedback at date-only granularity (admin only) |
| GET | /feedback | Anonymous Feedback Box web UI |
| GET | /api/chat/status | AI Assistant mode (`ai`/`basic`), remaining daily quota & starter chips (student/teacher/admin) |
| POST | /api/chat | Send prompt to AI Chatbot Assistant (role-scoped tools or basic fallback) (student/teacher/admin) |
| GET | /assistant | AI Chatbot Assistant web UI |

---

### Parent Alerts Configuration

The Parent Alert Engine evaluates low attendance and overdue fees according to configurable environment variables:

| Variable | Default | Description |
| --- | --- | --- |
| `ALERTS_ENABLED` | `true` | Master switch for the background alert scheduler |
| `ALERTS_DRY_RUN` | `true` | When true (or when `APP_ENV != "production"`), logs alerts without external SMTP/SMS calls |
| `ATTENDANCE_THRESHOLD_PERCENT` | `75` | Minimum required attendance percentage over the evaluation window |
| `ATTENDANCE_WINDOW_DAYS` | `30` | Number of days in the rolling attendance evaluation window |
| `MIN_SCHOOL_DAYS_FOR_ALERT` | `5` | Minimum attendance records required before alerting |
| `FEE_OVERDUE_GRACE_DAYS` | `0` | Grace period in days past the fee due date before triggering alert |
| `ALERT_MAX_ATTEMPTS` | `3` | Maximum delivery retry attempts for failed alerts |
| `ALERT_CRON` | `0 9 * * *` | Standard cron schedule evaluated in `Asia/Dhaka` timezone |
| `ALERT_LANG` | `en` | Alert message template language (`en` or `bn`) |
| `SCHOOL_NAME` | `Bidya Pathsala` | Institution name included in alert messages |
| `SMTP_HOST`, `SMTP_PORT` | `""`, `587` | SMTP server host and port with STARTTLS |
| `SMTP_USER`, `SMTP_PASSWORD` | `""`, `""` | SMTP authentication credentials |
| `SMTP_FROM` | `""` | Outgoing email sender address |
| `SMS_PROVIDER` | `log` | SMS gateway provider (`log` or `http`) |
| `SMS_API_URL` | `""` | Generic HTTP POST SMS gateway endpoint |
| `SMS_API_KEY`, `SMS_SENDER_ID`| `""`, `""` | SMS gateway credentials |

---

### Transcript & Certificates Configuration

The Auto Transcript & Certificate Generator produces official PDF documents with SHA256 snapshot hashing and embedded QR verification codes:

| Variable | Default | Description |
| --- | --- | --- |
| `TRANSCRIPT_SCHOOL_NAME` | `Bidya Pathsala` | Institution name printed on official transcript and certificate headers |
| `TRANSCRIPT_SCHOOL_ADDRESS` | `Zindabazar, Sylhet-3100, Bangladesh` | Official institutional address on document header |
| `TRANSCRIPT_SCHOOL_PHONE` | `+880 1700-000000` | Contact phone displayed on document headers |
| `TRANSCRIPT_SCHOOL_LOGO_PATH` | `web/static/img/logo.png` | Relative or absolute path to PNG school crest/logo |
| `TRANSCRIPT_PRINCIPAL_NAME` | `Headmaster / Principal` | Signatory name printed beneath the principal signature block |
| `PUBLIC_BASE_URL` | `http://localhost:8080` | Base URL used to construct the digital QR verification link |
| `FAIL_MAKES_GPA_ZERO` | `true` | When true, receiving an 'F' (0.0 GP) in any subject resets the exam and cumulative session GPA to 0.00 |

#### Student Profile Integration
The decoupled client-side widget in `web/static/js/transcript.js` automatically detects any element matching `#profile-actions[data-student-id]` and mounts an official "📜 Transcript" button that opens and downloads the student's official transcript.

---

### Smart Gate Check-In Configuration

The Smart Gate Check-In (QR Attendance) engine manages cryptographically signed student QR ID cards, rear-camera scanner check-in, arrival notifications, and batch card generation:

| Variable | Default | Description |
| --- | --- | --- |
| `QR_SECRET` | Fallback to `JWT_SECRET` | HMAC-SHA256 secret key used to sign and verify QR tokens |
| `GATE_TZ` | `Asia/Dhaka` | Timezone for gate opening hours, attendance dates, and check-in timestamps |
| `GATE_LATE_AFTER` | `09:00` | Cutoff time (`HH:MM`) after which check-in is recorded as `late` instead of `present` |
| `SCAN_COOLDOWN_SECONDS` | `5` | In-memory scan cooldown window to prevent redundant DB writes |
| `GATE_HOURS_ENFORCED` | `false` | When true, rejects scan attempts outside operating gate hours with 409 Conflict |
| `GATE_OPEN_FROM` | `07:00` | Gate morning opening time (`HH:MM`) |
| `GATE_OPEN_UNTIL` | `18:00` | Gate evening closing time (`HH:MM`) |
| `QR_PREFIX` | `VP` | Prefix for QR tokens (format: `<prefix>-<studentID>.<version>.<hmac20>`) |
| `GATE_SCHOOL_NAME` | `Bidya Pathsala` | Institution name printed on student ID cards and headers |

#### Demo Seeder
Seed demo accounts (1 admin, 2 gate staff, Class 10 with 2 sections, and 15 students with various edge cases):

```bash
go run cmd/seed-gate/main.go
```

- **Admin Login:** `admin@vidyapathsala.edu.bd` / `Admin@123`
- **Gate Staff Logins:** `gate1@vidyapathsala.edu.bd` / `Gate@123`, `gate2@vidyapathsala.edu.bd` / `Gate@123`
- **Student Logins:** `student1001@vidyapathsala.edu.bd` .. `student1015@vidyapathsala.edu.bd` / `Student@123`

#### Student Profile Integration
The standalone widget in `web/static/js/qr-card.js` automatically detects `#profile-actions[data-student-id]` if present on the student profile page. It safely mounts a "🪪 Download ID Card" button (and a "🔄 Regenerate QR" button for admins) without editing any shared profile templates.

---

### Merit List Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `MERIT_FAILED_EXCLUDED` | `true` | Exclude students with any `'F'` grade subject from merit rankings |
| `MERIT_TOPPER_COUNT` | `3` | Number of top rank levels displayed in toppers cards |

Seeder: `go run ./cmd/seed-merit` (30 students in `Class 8 Merit`, tie ranks, subject tie, failed student, incomplete student).

---

### Result Analytics Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `ANALYTICS_CACHE_TTL_SECONDS` | `60` | In-memory `sync.RWMutex` TTL cache duration (in seconds) for analytics responses |

Seeder: `go run ./cmd/seed-analytics` (28 students across uneven sections in `Class 9 Analytics`, 2 sessions, `class_test -> term -> final`).

---

### Peer Tutor Matching Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `STRONG_PERCENT` | `80` | Minimum average percentage required to become an eligible peer tutor |
| `WEAK_PERCENT` | `50` | Threshold below which a student's own subject is flagged as focus area |
| `MIN_RESULTS_FOR_ELIGIBILITY` | `2` | Minimum number of exam results needed in a subject for tutor eligibility |
| `MAX_PENDING_REQUESTS` | `3` | Maximum simultaneous outgoing pending tutoring requests per student |

Seeder: `go run ./cmd/seed-peer` (`Class 7 Peer` with learner, opted-in/out mentors, and sample requests).

---

### Visitor Gate Pass Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `VISITOR_DEFAULT_VALID_HOURS` | `8` | Default visitor pass validity window in hours |
| `VISITOR_MAX_STAY_HOURS` | `4` | Stay threshold in hours before flagging overstay |
| `GATE_TZ` | `Asia/Dhaka` | Reused timezone for validity windows, scan timestamps, and daily counters |

Seeder: `go run ./cmd/seed-visitors` (5 sample passes including overstay inside visitor).

---

### Activity Backups Configuration & Restore

| Variable | Default | Description |
| --- | --- | --- |
| `BACKUP_DIR` | `backups` | Directory for compressed archives (outside `web/static`, gitignored) |
| `BACKUP_RETENTION_DAYS` | `14` | Retention age in days for scheduled backups |
| `BACKUP_KEEP_MIN` | `3` | Minimum number of newest successful backups always kept |
| `BACKUP_CRON` | `0 2 * * *` | Cron schedule evaluated in `Asia/Dhaka` timezone |
| `BACKUPS_ENABLED` | `true` | Enable or disable recurring backup scheduler |
| `BACKUP_INCLUDE_UPLOADS` | `true` | Also archive regular files from `uploads/` during scheduled runs |
| `PG_DUMP_PATH` | `pg_dump` | Executable path/name for `pg_dump` |
| `BACKUP_MAX_RUN_SECONDS` | `300` | Execution timeout for backup jobs |

Manual Restore (CLI only — web restore is intentionally disabled):
```bash
gunzip -c backups/vp_YYYYMMDDTHHMMSSZ_xxxxxxxx.sql.gz | psql "$DATABASE_URL"
unzip backups/vp_YYYYMMDDTHHMMSSZ_xxxxxxxx_uploads.zip -d uploads/
```

Seeder: `go run ./cmd/seed-backups`.

---

### Yearly School Report Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `YEARLY_REPORT_CACHE_SECONDS` | `60` | Snapshot cache window in seconds per academic session (bypassed with `?force=true`) |
| `SCHOOL_NAME` | `Bidya Pathsala` | Institution heading printed on the A4 cover page and report header |
| `PRINCIPAL_NAME` | `Headmaster / Principal` | Signatory name printed on the cover sheet and official PDF signature block |

Seeder: `go run ./cmd/seed-yearly`.

---

### Fee Receipts & Online Payment Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `PAYMENT_MODE` | `simulated` | Active payment mode (`simulated` isolated demo gateway) |
| `PAYMENT_SIM_OTP` | `123456` | Demo OTP checked in constant time on `/pay/sim/:ref` (3 wrong tries = failed) |
| `PAYMENT_SESSION_MINUTES` | `15` | Expiry window in minutes for open payment checkouts |
| `ALLOW_PARTIAL_PAYMENT` | `false` | Permit manual partial fee settlements when true |
| `PAYMENT_WEBHOOK_SECRET` | `""` | HMAC-SHA256 callback signing key (derives with label from `JWT_SECRET` if unset) |
| `LATE_FINE_PER_DAY` | `0` | Optional informational daily overdue fine in BDT |

Seeder: `go run ./cmd/seed-fees`.

---

### Study Streaks & Badges Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `SCHOOL_DAY_MIN_COVERAGE` | `0.3` | Minimum active-student attendance ratio for a date to count as a school day |
| `STREAK_COUNTS_LATE` | `true` | Count `late` arrivals as attended when calculating streaks |
| `EARLY_BIRD_BEFORE` | `08:00` | Local `GATE_TZ` arrival cutoff (`HH:MM`) for the Early Bird QR badge |
| `ENGAGE_CRON` | `30 0 * * *` | Daily cron schedule in `GATE_TZ` (`Asia/Dhaka`) for badge evaluation |
| `ENGAGE_ENABLED` | `true` | Enable or disable daily background streak evaluation |

Seeder: `go run ./cmd/seed-engage`.

---

### Anonymous Feedback Box Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `FEEDBACK_MIN_RESPONSES` | `5` | Minimum reviewed responses before comments appear to a teacher |
| `FEEDBACK_MAX_PER_DAY` | `5` | Maximum daily submissions per user via unlinkable HMAC throttle tokens |
| `FEEDBACK_THROTTLE_SECRET` | `""` | HMAC-SHA256 secret for rate-limit tokens (derives from `JWT_SECRET` if unset) |

Seeder: `go run ./cmd/seed-feedback`.

---

### AI Chatbot Assistant Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `CHATBOT_ENABLED` | `true` | Enable or disable `/api/chat` and `/assistant` (503 when disabled) |
| `ANTHROPIC_API_KEY` | `""` | Optional Anthropic API key; runs zero-dependency `basic` rule-based mode when empty |
| `CHATBOT_MODEL` | `claude-haiku-5-5` | Anthropic Messages API model identifier used in `ai` mode |
| `CHATBOT_DAILY_LIMIT` | `30` | Maximum messages per user per Dhaka calendar day |
| `CHATBOT_PER_MINUTE` | `6` | In-memory per-user burst rate limit per minute |
| `CHATBOT_MAX_INPUT_CHARS` | `500` | Maximum characters accepted in a single user prompt |
| `CHATBOT_MAX_TOKENS` | `600` | Maximum output tokens requested from the model |
| `CHATBOT_TIMEOUT_SECONDS` | `20` | HTTP request timeout in seconds for Anthropic API calls |
| `CHATBOT_MAX_TOOL_ROUNDS` | `4` | Maximum consecutive tool-call rounds before stopping |
| `CHATBOT_HISTORY_MESSAGES` | `10` | Number of client-supplied prior turns accepted per request (chat text is never saved in PostgreSQL) |

Seeder: `go run ./cmd/seed-chatbot`.

---

## Authors

- **Koushik** — Foundation & smart analytics modules (Grade Forecaster, Seating Planner, Transcript Generator, Parent Alert Engine, QR Gate Check-In)
- **Badhon** — Foundation & smart operations modules (Bunk Tracker, Unified Calendar, Proxy Engine, Clubs Hub, Question Vault)

---

*Vidya Pathsala — bringing schools into the digital age.*