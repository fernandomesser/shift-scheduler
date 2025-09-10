# Shift Scheduler

A web-based employee scheduling application built with Go and HTMX that allows students to submit shift schedules and administrators to approve or reject them.

---

## Features

### For Students
- **Interactive Schedule Creation**: Drag and select time blocks to create work shifts  
- **Real-time Validation**: Immediate feedback on schedule constraints  
- **Schedule Submission**: Submit schedules for admin approval  
- **Status Tracking**: View current submission status (`Draft`, `Pending`, `Approved`, `Rejected`)  
- **Week View**: Visual representation of scheduled shifts  

### For Administrators
- **Schedule Review**: View all student submissions in a centralized dashboard  
- **Approval Workflow**: Approve, reject, or reset student schedules  
- **Comment System**: Add rejection comments for student feedback  
- **Status Management**: Track submission statuses across all students  

---

## Schedule Validation Rules
- **Weekly Hours**: 20–40 hours per week required  
- **Daily Limit**: Maximum 9 hours per day  
- **Minimum Block**: Each shift must be at least 3 hours  
- **Operating Hours**: Shifts between 8:00 AM – 6:00 PM only  
- **Weekdays Only**: Monday through Friday scheduling  

---

## Technologies Used
- **Backend**: Go (Golang)  
- **Frontend**: HTML templates with HTMX  
- **Routing**: Gorilla Mux  
- **Styling**: CSS with responsive design  
- **Authentication**: Session-based with cookies  

---

## Project Structure
```text
├── main.go              # Main application server
├── templates/           # HTML template files
│   ├── base.html        # Base template layout
│   ├── schedule.html    # Student scheduling interface  
│   ├── approval.html    # Admin approval dashboard
│   ├── week_view.html   # Week schedule display
│   └── login.html       # Login page
├── static/              # Static assets (CSS, JS)
└── README.md            # This file
