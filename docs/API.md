# Bidya Pathsala API Reference

All `/api/*` endpoints (unless marked **Public**) require a valid JWT in the `Authorization: Bearer <token>` header or the `bp_token` HTTP cookie. Role enforcement is applied via `middleware.RequireRole(...)`.

## 1. System, Auth, and Dashboard

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/` | Public | Redirects to `/login`. |
| `GET` | `/health` | Public | Returns service health and database status. |
| `GET` | `/login` | Public | Renders the login page. |
| `GET` | `/dashboard` | Public (auth checked client-side) | Renders the main role-aware dashboard. |
| `POST` | `/api/auth/login` | Public | Authenticates user credentials and issues a JWT. |
| `GET` | `/api/auth/me` | Authenticated | Returns the current user profile and role. |
| `GET` | `/api/dashboard/stats` | Authenticated | Returns summary KPI counts for the dashboard. |
| `GET` | `/api/dashboard/recent-activity` | Authenticated | Returns recent system activity entries. |

## 2. Students and Teachers Directory

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/students` | Web Page | Renders Student Directory page. |
| `GET` | `/api/students` | `admin`, `teacher` | Lists students with filtering and pagination. |
| `GET` | `/api/students/lookups` | `admin`, `teacher` | Returns classes and sections for student forms. |
| `GET` | `/api/students/:id` | Authenticated (ownership enforced) | Returns a single student profile. |
| `POST` | `/api/students` | `admin` | Creates a new student user and profile. |
| `PUT` | `/api/students/:id` | `admin` | Updates student profile details. |
| `DELETE` | `/api/students/:id` | `admin` | Soft-deletes a student record. |
| `GET` | `/teachers` | Web Page | Renders Teacher Directory page. |
| `GET` | `/api/teachers` | Authenticated | Lists teacher profiles. |
| `GET` | `/api/teachers/lookups` | Authenticated | Returns classes and subjects for teacher assignment. |
| `GET` | `/api/teachers/:id` | Authenticated | Returns a single teacher profile. |
| `POST` | `/api/teachers` | `admin` | Creates a new teacher user and profile. |
| `POST` | `/api/teachers/assign-subject` | `admin` | Assigns a teacher to a subject and class. |
| `PUT` | `/api/teachers/:id` | `admin` | Updates teacher profile details. |
| `DELETE` | `/api/teachers/:id` | `admin` | Soft-deletes a teacher record. |

## 3. Exams, Results, Merit List, Analytics, and Grade Forecaster

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/results` | Web Page | Renders Exams and Results page. |
| `GET` | `/api/results/lookups` | `admin`, `teacher`, `student` | Returns classes, subjects, and exams. |
| `GET` | `/api/results/exams` | `admin`, `teacher`, `student` | Lists exams. |
| `GET` | `/api/results/gpa` | `admin`, `teacher`, `student` | Computes 5.0-scale GPA summary. |
| `GET` | `/api/results` | `admin`, `teacher`, `student` | Lists student exam marks. |
| `POST` | `/api/results/exams` | `admin`, `teacher` | Creates an exam definition. |
| `POST` | `/api/results` | `admin`, `teacher` | Creates or updates a student's subject mark. |
| `DELETE` | `/api/results/:id` | `admin` | Deletes a result record. |
| `GET` | `/merit` | Web Page | Renders Merit List page. |
| `GET` | `/api/merit/lookups` | Authenticated | Returns classes, sections, and exams for merit filters. |
| `GET` | `/api/merit` | `admin`, `teacher` | Computes class/section merit rankings with tie flags. |
| `GET` | `/api/merit/toppers` | `admin`, `teacher` | Returns top-N ranked students. |
| `GET` | `/api/merit/subject-highest` | `admin`, `teacher` | Returns highest scorers per subject. |
| `GET` | `/api/merit/export.csv` | `admin`, `teacher` | Exports merit list as CSV. |
| `GET` | `/api/merit/export.pdf` | `admin`, `teacher` | Exports formatted merit list as PDF. |
| `GET` | `/api/merit/mine` | `student` | Returns the student's published merit rank. |
| `POST` | `/api/merit/publish` | `admin` | Publishes merit rankings for an exam. |
| `DELETE` | `/api/merit/publish` | `admin` | Unpublishes merit rankings for an exam. |
| `GET` | `/analytics` | Web Page | Renders Result Analytics page. |
| `GET` | `/api/analytics/lookups` | `admin`, `teacher` | Returns filter options for analytics. |
| `GET` | `/api/analytics/overview` | `admin`, `teacher` | Returns pass rate, average GPA, and summary stats. |
| `GET` | `/api/analytics/subjects` | `admin`, `teacher` | Returns subject difficulty and pass-rate metrics. |
| `GET` | `/api/analytics/distribution` | `admin`, `teacher` | Returns grade and GPA distribution buckets. |
| `GET` | `/api/analytics/sections` | `admin`, `teacher` | Returns section-to-section comparison metrics. |
| `GET` | `/api/analytics/trend` | `admin`, `teacher` | Returns exam/session performance trends. |
| `GET` | `/api/analytics/export.csv` | `admin`, `teacher` | Exports analytics dataset as CSV. |
| `GET` | `/forecast` | Web Page | Renders Grade Forecaster page. |
| `GET` | `/api/forecast` | Authenticated | Computes baseline GPA forecast for a student. |
| `POST` | `/api/forecast/simulate` | Authenticated | Runs what-if GPA simulation across all exam types. |
| `GET` | `/api/forecast/target` | Authenticated | Calculates required marks for a target GPA. |
| `GET` | `/api/forecast/students` | Authenticated (staff-scoped) | Lists students for staff forecast selection. |

## 4. Exam Seating Plan, Transcripts, and Certificates

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/seating` | Web Page | Renders Exam Seating Planner page. |
| `GET` | `/seating/halls` | Web Page | Renders Exam Halls configuration page. |
| `GET` | `/api/exam-halls` | `admin` | Lists configured exam halls. |
| `POST` | `/api/exam-halls` | `admin` | Creates an exam hall layout. |
| `PUT` | `/api/exam-halls/:id` | `admin` | Updates an exam hall layout. |
| `DELETE` | `/api/exam-halls/:id` | `admin` | Deletes an exam hall. |
| `GET` | `/api/seating-plan/lookups` | `admin` | Returns exams and class counts for seating generation. |
| `GET` | `/api/seating-plan/mine` | Authenticated | Returns the signed-in student's assigned seat. |
| `GET` | `/api/seating-plan` | `admin` | Loads an existing seating plan by `exam_id`. |
| `POST` | `/api/seating-plan` | `admin` | Generates a shuffled/allocated seating plan. |
| `GET` | `/api/seating-plan/:id` | `admin`, `teacher` | Fetches a seating plan by ID. |
| `POST` | `/api/seating-plan/:id/publish` | `admin` | Publishes a seating plan to students. |
| `GET` | `/api/seating-plan/:id/export.csv` | `admin` | Exports seating assignments as CSV. |
| `DELETE` | `/api/seating-plan/:id` | `admin` | Deletes a seating plan. |
| `GET` | `/transcripts` | Web Page | Renders Transcripts and Certificates page. |
| `GET` | `/api/transcripts/students` | `admin` | Lists students for transcript/certificate issuance. |
| `GET` | `/api/transcripts/documents` | `admin` | Lists issued document records and hashes. |
| `POST` | `/api/transcripts/revoke/:id` | `admin` | Revokes an issued transcript or certificate. |
| `GET` | `/api/certificates/testimonial/:student_id` | `admin` | Generates testimonial PDF. |
| `GET` | `/api/certificates/bonafide/:student_id` | `admin` | Generates bonafide certificate PDF. |
| `GET` | `/api/certificates/:type/:student_id` | `admin` | Generates certificate PDF by type. |
| `GET` | `/api/transcripts/pdf` | Authenticated | Generates PDF transcript for current/query student. |
| `GET` | `/api/transcripts/:student_id` | Authenticated | Generates PDF transcript for a specific student. |
| `GET` | `/verify/:cert_number` | Public | Renders public QR verification page for documents. |
| `GET` | `/api/verify/:cert_number` | Public | Returns JSON verification status for a document. |

## 5. Fee Management, Online Payment Simulation, and Receipts

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/fees` | Web Page | Renders Fee Management page. |
| `GET` | `/api/fees/mine` | `student` | Lists the student's fee invoices. |
| `POST` | `/api/payments` | `student` | Initiates an online payment session (server-computed total). |
| `GET` | `/api/payments/mine` | `student` | Lists the student's payment attempts. |
| `GET` | `/api/receipts/mine` | `student` | Lists the student's issued receipts. |
| `GET` | `/api/fee-structures` | `admin` | Lists fee structures by class/month. |
| `PUT` | `/api/fee-structures` | `admin` | Creates or updates a fee structure. |
| `POST` | `/api/fees/generate` | `admin` | Generates monthly tuition invoices. |
| `GET` | `/api/fees/summary` | `admin` | Returns billing and collection summary metrics. |
| `GET` | `/api/fees/export.csv` | `admin` | Exports fee records as CSV. |
| `GET` | `/api/fees` | `admin` | Lists all student fee invoices with filters. |
| `POST` | `/api/payments/cash` | `admin` | Records a cash payment and issues a receipt. |
| `GET` | `/api/payments` | `admin` | Lists all payment records. |
| `GET` | `/api/payments/:ref` | `student`, `admin` | Fetches payment session details by reference. |
| `GET` | `/api/receipts/:number/pdf` | `student`, `admin` | Downloads the official fee receipt PDF. |
| `POST` | `/api/receipts/:number/void` | `admin` | Voids an issued fee receipt. |
| `GET` | `/pay/sim/:ref` | Public | Renders sandbox wallet/OTP checkout page. |
| `POST` | `/api/pay-sim/:ref/wallet` | Public | Submits sandbox wallet identifier for payment ref. |
| `POST` | `/api/pay-sim/:ref/otp` | Public | Verifies sandbox OTP and completes payment idempotently. |
| `POST` | `/api/pay-sim/:ref/cancel` | Public | Cancels a pending sandbox payment session. |
| `GET` | `/verify-receipt/:number` | Public | Renders public receipt verification page. |
| `GET` | `/api/receipts/verify/:number` | Public | Returns JSON verification status for a receipt. |

## 6. Attendance, Gate QR Scanner, Face Verification, and Visitor Pass

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/gate` | Web Page | Renders Gate QR Scanner page. |
| `GET` | `/gate/cards` | Web Page | Renders ID Cards and QR Passes page. |
| `POST` | `/api/attendance/scan` | `admin`, `gate_staff` | Verifies HMAC QR token and records attendance. |
| `GET` | `/api/gate/today` | `admin`, `gate_staff` | Returns today's gate check-in summary. |
| `GET` | `/api/gate/cards` | `admin` | Downloads batch student ID card PDFs. |
| `GET` | `/api/gate/lookups` | `admin` | Returns classes and students for ID card generation. |
| `POST` | `/api/gate/qr/:student_id/regenerate` | `admin` | Rotates a student's QR token. |
| `GET` | `/api/gate/qr/:student_id` | Authenticated (ownership enforced) | Returns student QR PNG image. |
| `GET` | `/api/gate/card/:student_id` | Authenticated (ownership enforced) | Downloads single student ID card PDF. |
| `GET` | `/api/gate/photo/:student_id` | Authenticated | Serves student photo for ID card display. |
| `GET` | `/margin` | Web Page | Renders Attendance Margin & Face Verification page. |
| `GET` | `/api/attendance/margin/students` | `admin`, `teacher` | Lists students for attendance marking/lookup. |
| `POST` | `/api/attendance/mark` | `admin`, `teacher` | Marks class attendance. |
| `GET` | `/api/attendance/margin` | Authenticated | Computes 75% attendance margin for student/query. |
| `GET` | `/api/attendance/margin/:student_id` | Authenticated | Computes 75% attendance margin for a student ID. |
| `POST` | `/api/attendance/verify-checkpoint` | Authenticated | Verifies location/Wi-Fi attendance checkpoint. |
| `POST` | `/api/attendance/face/register` | Authenticated | Registers student face descriptor/reference. |
| `POST` | `/api/attendance/face/checkin` | Authenticated | Verifies face check-in with location/Wi-Fi metadata. |
| `GET` | `/visitors` | Web Page | Renders Visitor Gate Pass page. |
| `POST` | `/api/visitors/passes` | `admin`, `gate_staff` | Issues a `VPVIS1:` HMAC-signed visitor pass. |
| `GET` | `/api/visitors/passes` | `admin`, `gate_staff` | Lists visitor passes. |
| `GET` | `/api/visitors/passes/:id` | `admin`, `gate_staff` | Gets visitor pass details. |
| `POST` | `/api/visitors/passes/:id/cancel` | `admin`, `gate_staff` | Cancels an active visitor pass. |
| `POST` | `/api/visitors/passes/:id/regenerate` | `admin`, `gate_staff` | Regenerates QR token for a visitor pass. |
| `GET` | `/api/visitors/passes/:id/qr` | `admin`, `gate_staff` | Returns visitor pass QR PNG. |
| `GET` | `/api/visitors/passes/:id/pdf` | `admin`, `gate_staff` | Downloads A6 printable visitor pass PDF. |
| `POST` | `/api/visitors/scan` | `admin`, `gate_staff` | Scans visitor pass for check-in or check-out. |
| `GET` | `/api/visitors/today` | `admin`, `gate_staff` | Lists today's visitor logs. |
| `GET` | `/api/visitors/inside` | `admin`, `gate_staff` | Lists visitors currently inside campus. |
| `GET` | `/api/visitors/lookups` | `admin`, `gate_staff` | Returns host/department lookups. |
| `GET` | `/api/visitors/export.csv` | `admin` | Exports visitor logs as CSV. |

## 7. Homework, Peer Tutor, Calendar, Smart Proxy, and Academics

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/homework` | Web Page | Renders dual-view Homework and Assignments page. |
| `GET` | `/api/homework/lookups` | `admin`, `teacher`, `student` | Returns classes and subjects for homework. |
| `GET` | `/api/homework` | `admin`, `teacher`, `student` | Lists assignments. |
| `POST` | `/api/homework/upload` | `admin`, `teacher`, `student` | Uploads assignment or submission image (`PNG`/`JPEG`/`WEBP`). |
| `POST` | `/api/homework/:id/submit` | `admin`, `teacher`, `student` | Submits homework answer and optional image. |
| `POST` | `/api/homework` | `admin`, `teacher` | Creates a homework/assignment entry. |
| `DELETE` | `/api/homework/:id` | `admin`, `teacher` | Deletes a homework entry. |
| `GET` | `/api/homework/:id/submissions` | `admin`, `teacher` | Lists student submissions for an assignment. |
| `POST` | `/api/homework/submissions/:sub_id/grade` | `admin`, `teacher` | Grades and adds remarks to a submission. |
| `GET` | `/peer-tutor` | Web Page | Renders Peer Tutor Matching page. |
| `GET` | `/api/peer/me` | `student` | Returns student's peer tutor opt-in profiles. |
| `PUT` | `/api/peer/profile` | `student` | Updates opt-in status and subject availability. |
| `GET` | `/api/peer/suggestions` | `student` | Lists eligible same-class peer tutors. |
| `GET` | `/api/peer/requests` | `student` | Lists outgoing and incoming tutoring requests. |
| `POST` | `/api/peer/requests` | `student` | Sends a tutoring request. |
| `POST` | `/api/peer/requests/:id/accept` | `student` | Accepts a tutoring request. |
| `POST` | `/api/peer/requests/:id/decline` | `student` | Declines a tutoring request. |
| `POST` | `/api/peer/requests/:id/cancel` | `student` | Cancels an outgoing request. |
| `POST` | `/api/peer/requests/:id/complete` | `student` | Marks a tutoring session completed. |
| `GET` | `/api/peer/stats` | `admin`, `teacher` | Returns anonymized subject supply/activity stats. |
| `GET` | `/api/peer/rank-pairs` | `admin`, `teacher` | Computes class-wise `#1 <-> #N` rank pairs. |
| `GET` | `/api/peer/rank-pairs.pdf` | `admin`, `teacher` | Exports class-wise rank pairs as a PDF. |
| `GET` | `/calendar` | Web Page | Renders Unified Academic Calendar page. |
| `GET` | `/api/calendar/events` | Authenticated | Lists calendar events. |
| `GET` | `/api/calendar/export.ics` | Authenticated | Exports calendar events as `.ics`. |
| `POST` | `/api/calendar/events` | `admin`, `teacher` | Creates a calendar event. |
| `PUT` | `/api/calendar/events/:id` | `admin`, `teacher` | Updates a calendar event. |
| `DELETE` | `/api/calendar/events/:id` | `admin`, `teacher` | Deletes a calendar event. |
| `GET` | `/proxy` | Web Page (and `/api/proxy`) | Renders Smart Proxy Teacher page. |
| `POST` | `/proxy/auto-assign` | Web / API (`/api/proxy/auto-assign`) | Auto-assigns free substitute teachers. |
| `POST` | `/proxy/assign` | Web / API (`/api/proxy/assign`) | Alias for auto-assigning substitute teachers. |
| `POST` | `/proxy/:id/respond` | Web / API (`/api/proxy/:id/respond`) | Substitute responds to proxy request. |
| `POST` | `/proxy/:id/cancel` | Web / API (`/api/proxy/:id/cancel`) | Cancels a proxy assignment. |
| `POST` | `/proxy/assignments/:id/cancel` | Web / API (`/api/proxy/assignments/:id/cancel`) | Cancels a proxy assignment by assignment path. |
| `POST` | `/proxy/notifications/:id/read` | Web / API (`/api/proxy/notifications/:id/read`) | Marks proxy notification as read. |
| `GET` | `/study-tracker` | Legacy Web Group | Legacy Study & Exam Tracker endpoints (`GET`, `POST /goal`, `/topics`, `/topics/update`, `/topics/delete`, `/logs`). |

## 8. Campus Life (Library, Canteen, Question Bank, Doubt Desk, Notice Board, Lost and Found, Clubs)

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/library` | Web Page | Renders Smart Library (staff) page. |
| `GET` | `/library/student` | Web Page | Renders My Library (student) page. |
| `POST` | `/library/books`, `/issue`, `/request-return`, `/return`, `/pin`, `/renew`, `/lost`, `/reserve`, `/pay-fine` | Form / Web Handlers | Manages book catalog, issuing, returns, reservations, and fines. |
| `GET` | `/canteen` | Web Page | Renders Smart Canteen page. |
| `POST` | `/canteen/checkout`, `/pay`, `/limit`, `/pin` | Form / Web Handlers | Handles canteen orders, due payments, daily limits, and PINs. |
| `GET` | `/question-bank` | Web Page (and `/api/question-bank`) | Renders Question Bank Vault page. |
| `POST` | `/question-bank`, `/:id/approve`, `/:id/ai-hint`, `/:id/delete` | Web / API Handlers | Creates, approves, deletes entries, and generates AI hints. |
| `GET` | `/doubt`, `/doubt/teacher`, `/doubt/student`, `/doubt/similar` | Web Pages | Renders Doubt Board (student) and Doubt Desk (teacher), plus similarity check. |
| `POST` | `/doubt/create`, `/same`, `/reply`, `/accept-reply`, `/status` | Form / Web Handlers | Posts doubts, marks same-doubt, replies, accepts answers, and updates status. |
| `GET` | `/notices`, `/notices/admin` | Web Pages | Renders Notice Board and Admin Notice management page. |
| `POST` | `/notices`, `/:id/pin`, `/:id/delete`, `/:id/read` | Form / Web Handlers | Creates, pins, deletes notices, and records read receipts. |
| `GET` | `/lost-found`, `/lost-found/admin` | Web Pages | Renders Lost and Found board and Admin review page. |
| `POST` | `/lost-found/report`, `/claim`, `/claims/:claimId/review`, `/items/:itemId/return`, `/matches/approve` | Form / Web Handlers | Reports lost/found items, submits/reviews claims, marks returns, approves matches. |
| `GET` | `/clubs`, `/clubs/admin` | Web / API (`/api/clubs*`) | Renders Clubs & Events Hub and Admin management page. |
| `POST` | `/clubs`, `/members`, `/members/:memberId/remove`, `/join-requests`, `/join-requests/:reqId/review`, `/events`, `/events/:eventId/status`, `/events/:eventId/rsvp`, `/achievements`, `/achievements/:achId/delete`, `/polls`, `/polls/:pollId/vote` | Web / API Handlers | Manages clubs, memberships, events, RSVPs, achievements, and polls. |

## 9. Engagement, Anonymous Feedback, AI Chatbot, Alerts, Backups, Yearly Report

| Method | Path | Access / Roles | Description |
| --- | --- | --- | --- |
| `GET` | `/achievements` | Web Page | Renders Study Streaks & Badges page (direct URL). |
| `GET` | `/api/engage/me` | `student` | Returns student streak summary and earned badges. |
| `PUT` | `/api/engage/board-optin` | `student` | Updates opt-in status for class streak board. |
| `GET` | `/api/engage/board` | `student` | Returns opted-in same-class streak leaderboard. |
| `GET` | `/api/engage/badges` | `student`, `teacher`, `admin` | Lists available badge definitions. |
| `GET` | `/api/engage/overview` | `admin`, `teacher` | Returns class streak overview metrics. |
| `POST` | `/api/engage/recalculate` | `admin` | Triggers manual streak and badge recalculation. |
| `GET` | `/feedback` | Web Page | Renders dual-view Anonymous Feedback Box page. |
| `GET` | `/api/feedback/lookups` | `student`, `teacher`, `admin` | Returns teachers and subjects for feedback target selection. |
| `POST` | `/api/feedback` | `student`, `teacher`, `admin` | Submits anonymous feedback (no user ID or exact timestamp stored). |
| `GET` | `/api/feedback/responses` | `student`, `teacher`, `admin` | Lists published "You Said, We Did" responses. |
| `GET` | `/api/feedback/teacher/summary` | `teacher` | Returns teacher rating summary. |
| `GET` | `/api/feedback/teacher/comments` | `teacher` | Returns anonymized teacher comments (minimum response threshold enforced). |
| `GET` | `/api/feedback` | `admin` | Lists all feedback entries for moderation. |
| `PATCH` | `/api/feedback/:id` | `admin` | Moderates feedback status, urgency, flags, and public responses. |
| `GET` | `/api/feedback/stats` | `admin` | Returns aggregate feedback analytics. |
| `GET` | `/api/feedback/export.csv` | `admin` | Exports moderated feedback as CSV. |
| `GET` | `/assistant` | Web Page | Renders AI Chatbot Assistant page. |
| `GET` | `/api/chat/status` | `student`, `teacher`, `admin` | Returns chatbot mode (AI vs fallback) and remaining quota. |
| `POST` | `/api/chat` | `student`, `teacher`, `admin` | Sends text, image (Vision), or parsed document prompt. |
| `POST` | `/api/chat/parse-file` | `student`, `teacher`, `admin` | Extracts text from `.pdf`, `.txt`, `.csv`, `.md`, or `.json` files. |
| `GET` | `/alerts` | Web Page | Renders Parent Alerts console. |
| `GET` | `/api/alerts` | `admin` | Lists dispatched and pending parent alerts. |
| `GET` | `/api/alerts/stats` | `admin` | Returns alert delivery statistics. |
| `POST` | `/api/alerts/run` | `admin` | Triggers an on-demand parent alert scan. |
| `GET` | `/api/alerts/settings` | `admin` | Returns current alert engine configuration. |
| `POST` | `/api/alerts/resend/:id` | `admin` | Resends a failed alert. |
| `GET` | `/backups` | Web Page | Renders Activity Backups console. |
| `GET` | `/api/backups/status` | `admin` | Returns backup engine status and disk check. |
| `GET` | `/api/backups` | `admin` | Lists recorded backup archives. |
| `POST` | `/api/backups` | `admin` | Triggers a new database/uploads backup. |
| `POST` | `/api/backups/verify/:id` | `admin` | Verifies SHA256 integrity of a backup file. |
| `GET` | `/api/backups/:id/download` | `admin` | Downloads a backup archive safely. |
| `DELETE` | `/api/backups/:id` | `admin` | Deletes a backup archive. |
| `GET` | `/yearly-report` | Web Page | Renders Yearly School Report page. |
| `GET` | `/api/yearly-report/lookups` | `admin` | Returns available academic years/sessions. |
| `GET` | `/api/yearly-report` | `admin` | Returns aggregated yearly school report metrics. |
| `GET` | `/api/yearly-report/history` | `admin` | Lists previously generated report snapshots. |
| `GET` | `/api/yearly-report/pdf` | `admin` | Downloads formatted A4 Yearly School Report PDF. |
