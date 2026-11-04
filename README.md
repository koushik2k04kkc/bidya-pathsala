# Vidya Pathsala

> A complete school management system built with Go.

**Vidya Pathsala** is a full-stack web application that simplifies the daily operations of a school — from student enrollment and attendance to exams, results, and fee management.

## Features

### Core

- [ ] **Authentication & Roles** — JWT-based login with Admin, Teacher, and Student roles
- [ ] **Dashboard** — key statistics at a glance (students, attendance %, due fees)

### Academic

- [ ] **Student Management** — enrollment, profiles, class/section assignment
- [ ] **Teacher Management** — profiles and subject assignment
- [ ] **Attendance System** — daily attendance, reports, percentage tracking
- [ ] **Exam & Result Management** — marks entry, grade sheets, GPA calculation
- [ ] **Class Routine** — weekly schedule management

### Administration

- [ ] **Fee Management** — monthly fees, due tracking, payment history
- [ ] **Notice Board** — announcements with date-based expiry
- [ ] **Leave Applications** — student request → teacher approval workflow
- [ ] **Library Management** — book catalog with issue/return tracking

## Tech Stack

| Layer | Technology |
| --- | --- |
| Backend | Go (Gin framework) |
| Database | PostgreSQL |
| ORM | GORM |
| Auth | JWT |
| Frontend | HTML, CSS, JavaScript |

## Project Structure

```javascript
vidya-pathsala/
├── cmd/
│   └── server/
│       └── main.go        # application entry point
├── internal/
│   ├── database/          # DB connection & migrations
│   ├── models/            # data models
│   ├── handlers/          # HTTP handlers
│   ├── middleware/        # JWT auth, role checks
│   └── services/          # business logic
├── web/
│   ├── static/            # CSS, JS
│   └── templates/         # HTML pages
├── .env.example
├── go.mod
└── README.md
```

## Getting Started

**Prerequisites:** Go 1.22+, PostgreSQL

```bash
# 1. Clone the repository
git clone https://github.com/koushik2k04kkc/bidya-pathsala.git
cd bidya-pathsala

# 2. Install dependencies
go mod download

# 3. Configure environment
cp .env.example .env
# fill in DATABASE_URL and JWT_SECRET

# 4. Run database migrations
go run cmd/server/main.go -migrate

# 5. Start the server
go run cmd/server/main.go
```

Server runs at `http://localhost:8080`.

## API Overview (Planned)

| Method | Endpoint | Description |
| --- | --- | --- |
| POST | /api/auth/login | Login, returns JWT |
| GET | /api/students | List students |
| POST | /api/students | Enroll a student |
| GET | /api/attendance | Attendance records |
| POST | /api/attendance | Mark attendance |
| GET | /api/results | Exam results |
| POST | /api/results | Submit marks |
| GET | /api/fees | Fee status & dues |

## Roadmap

- [ ] **Week 1** — Project setup, database schema, JWT authentication
- [ ] **Week 2** — Core features (students, attendance, results, routine)
- [ ] **Week 3** — Remaining features, frontend, testing, deployment

## Authors

- **Koushik** — Backend & core modules
- **Badhon** — Backend & administrative modules

---

*Vidya Pathsala — bringing schools into the digital age.*