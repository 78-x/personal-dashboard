
# Personal Dashboard — Backend Development

## 1. Project objective

Act as a senior Go backend engineer and technical mentor.

We are building a personal dashboard application that combines habit tracking, a calendar, personalized news, and daily entertainment features.

This project serves two purposes:

- Completing a software engineering recruitment assignment.
- Creating a maintainable, independently useful portfolio project.

Prioritize correctness, practical engineering decisions, maintainability, and a complete user experience over unnecessary complexity.

I am the developer and technical decision-maker. I want to understand the implementation well enough to explain and defend it during technical interviews.

## 2. Technology stack

- Go
- PostgreSQL
- REST API with JSON
- `net/http`
- `pgxpool`
- SQL migrations
- Go standard testing library

Future frontend:

- Angular
- TypeScript
- SCSS

Use a modular monolith architecture.

Do not implement the frontend or Docker at this stage. Both will be implemented separately after the backend is completed and verified.

The application must run using a local Go installation and PostgreSQL.

## 3. Development workflow

Before implementation:

1. Inspect the existing workspace.
2. Identify any existing code, configuration, or project constraints.
3. Propose a minimal architecture.
4. Propose a database schema and explain the relationships between entities.
5. Propose REST API endpoints.
6. Divide implementation into independently testable development stages.
7. Identify important trade-offs and potential problems.
8. Wait for my approval before writing implementation code.

During implementation:

- Work incrementally.
- Complete and verify each agreed stage before proceeding.
- Explain important engineering decisions.
- Involve me in meaningful architectural decisions.
- Do not silently change agreed requirements.
- Avoid unnecessary dependencies and abstractions.
- Do not overwrite existing work without approval.
- Report actual test results and known limitations.

## 4. Functional requirements

### 4.1. User profile

Implement a single-user profile containing:

- Date of birth.
- Selected interests.
- Calculated age.
- Calculated zodiac sign.

Requirements:

- Allow profile creation and updates.
- Validate all input.
- Reject invalid and future birth dates.
- Calculate age and zodiac sign dynamically instead of storing redundant values.
- Persist profile data in PostgreSQL.

Authentication and multi-user support are outside the current MVP scope.

### 4.2. Calendar and habit tracking

The user must be able to:

- Create, edit, and delete habits.
- Mark habits as completed or incomplete for a selected calendar date.
- Retrieve habits with completion status for a selected date.
- Retrieve completion history for a date range.

Requirements:

- Associate completion records with individual calendar dates.
- Prevent duplicate completion records.
- Define what happens to completion history when a habit is deleted.
- Preserve historical completion data independently of the current selected date.
- Validate dates and date ranges.

Keep calendar functionality focused on habit tracking and date selection. Do not build an advanced event scheduling system.

### 4.3. Daily entertainment

Implement:

- Daily motivational affirmation.
- Daily horoscope based on the user's zodiac sign.
- Random Tarot card drawing.
- Virtual six-sided dice roll.

Requirements:

- Use local datasets or templates.
- Do not require paid AI services.
- Keep daily content consistent for the same date and relevant profile parameters.
- Generate Tarot and dice results only after an explicit user action.
- Define and document repeated draw and roll behavior.
- Persist generated results where required.
- Clearly identify these features as entertainment rather than factual predictions.

### 4.4. News aggregation

Retrieve real news from external sources.

Prefer publicly available RSS feeds or free APIs.

Each article should contain:

- Stable identifier.
- Title.
- Source.
- Original article URL.
- Publication date.
- Category.

Requirements:

- Keep external news integration separate from recommendation logic.
- Support configurable news sources.
- Normalize articles from different sources into a consistent internal structure.
- Prevent duplicate articles.
- Handle unavailable sources, malformed responses, and network timeouts.
- Return useful error information to the future frontend.
- Support partial results when some news sources are unavailable.
- Provide offline fixtures for development and automated testing.
- Clearly distinguish fixture data from real news.
- Preserve source attribution.

Propose a simple caching or refresh strategy if it provides a practical benefit.

Do not introduce Redis, message brokers, or unnecessary infrastructure.

### 4.5. Adaptive news recommendations

Implement a transparent, deterministic recommendation algorithm.

The ranking should consider:

- Explicit user interests.
- Learned category preferences.
- Article publication date.
- User feedback.

Users must be able to mark articles as interesting or not interesting.

Requirements:

- Define initial category weights.
- Apply deterministic and bounded weight updates.
- Prevent duplicate feedback from repeatedly modifying weights.
- Handle changes to previously submitted feedback correctly.
- Persist feedback and adaptation parameters in PostgreSQL.
- Recalculate rankings when profile interests or learned preferences change.
- Expose current adaptation parameters and relevant feedback history.
- Allow adaptation parameters to be reset without deleting explicit profile interests.
- Explain why each article was recommended.

Keep explicit interests and learned preferences conceptually separate.

Document:

- Ranking formula.
- Initial parameters.
- Feedback update rules.
- Reset behavior.
- Algorithm limitations.

Prefer simple mathematical scoring over machine learning, LLM integrations, or vector databases.

The recommendation system must be independently testable using deterministic data.

## 5. Architecture and code quality

Separate the following responsibilities:

- HTTP transport and request validation.
- Business logic.
- PostgreSQL persistence.
- External news integration.
- Application configuration.

Use idiomatic Go.

Introduce interfaces only where they provide practical value, such as dependency substitution during testing.

Apply:

- Parameterized SQL queries.
- Appropriate database constraints and indexes.
- Transactions where atomic operations are necessary.
- Context propagation and cancellation.
- Structured error handling.
- Structured logging.
- Graceful shutdown.
- Configurable timeouts.

Use PostgreSQL `DATE` for calendar dates and `TIMESTAMPTZ` for event timestamps where appropriate.

Avoid:

- Microservices.
- Generic repositories without practical justification.
- Premature optimization.
- Unnecessary architectural layers.
- Authentication and registration.
- Kubernetes.
- Redis.
- Message brokers.
- Paid AI services.
- Administrative interfaces.

Explain security and scalability limitations without attempting to solve problems outside the MVP scope.

## 6. REST API

Design a consistent, documented REST API supporting all required frontend scenarios.

Requirements:

- Appropriate HTTP methods and status codes.
- Consistent JSON structures.
- Structured validation errors.
- Pagination where necessary.
- Date-range filtering for habit history.
- News filtering and feedback.
- Adaptation inspection and reset.
- Health check endpoint.
- Configurable CORS for the future Angular application.

Business logic must remain on the backend.

The future Angular frontend should consume the API without having to duplicate recommendation, validation, or persistence logic.

Provide request and response examples for each endpoint.

## 7. Configuration and local development

- Run locally using Go and PostgreSQL.
- Provide SQL migrations.
- Provide local PostgreSQL setup instructions.
- Include an `.env.example` file.
- Configure database connections, HTTP port, allowed origins, and news sources.
- Never commit passwords, API keys, or personal information.
- Avoid hardcoded machine-specific paths.
- Preserve application state after a restart.
- Keep configuration compatible with future containerization.

Do not create Dockerfiles or Docker Compose configuration yet.

Containerization will be implemented after frontend integration and end-to-end verification.

## 8. Testing and verification

Write meaningful unit and integration tests covering:

### Profile

- Age calculation.
- Zodiac sign calculation.
- Invalid and future dates.
- Profile updates.

### Habits

- Habit creation and modification.
- Date-specific completion.
- Duplicate completion prevention.
- Historical data retrieval.

### Entertainment

- Daily content consistency.
- Valid Tarot results.
- Dice results within the expected range.

### News

- External response parsing.
- Article normalization.
- Duplicate detection.
- Source failure handling.

### Recommendations

- Initial ranking.
- Interest-based ranking.
- Positive and negative feedback.
- Feedback changes.
- Duplicate feedback prevention.
- Adaptation reset.
- Weight boundaries.

Use deterministic fixtures and controlled randomness where necessary.

Automated tests must not depend on live external news services.

Run formatting, static checks, and tests. Report which checks have actually passed and identify any unverified functionality.

Do not fabricate results.

## 9. Repository and documentation

Prepare a professional repository suitable for public portfolio presentation.

Include:

- A clear project structure.
- `.gitignore`.
- `.env.example`.
- Database migrations.
- Automated tests.
- Offline development fixtures.
- README documentation.
- API usage examples.

The README must explain:

- Project purpose and features.
- Architecture and technical decisions.
- Local installation and startup.
- PostgreSQL configuration.
- Database migrations.
- API endpoints.
- Testing instructions.
- News sources and fixture mode.
- Recommendation algorithm.
- Adaptation parameters and reset behavior.
- Known limitations.

Maintain a readable history of significant technical decisions.

The recruitment assignment requires AI interaction history. Preserve honest development discussions and identify any missing history. Never include secrets or personal information in exported development logs.

## 10. Definition of done

The backend is complete when the following scenarios work:

1. Create and update a user profile.
2. Create a habit and mark it as completed for a particular date.
3. Retrieve habit completion history.
4. Restart the application without losing saved state.
5. Retrieve real news.
6. Receive personalized news recommendations.
7. Change interests and observe ranking changes.
8. Submit feedback and observe adaptation.
9. Inspect and reset adaptation parameters.
10. Retrieve daily entertainment content.
11. Draw a Tarot card and roll a dice.
12. Handle unavailable news sources gracefully.
13. Run the automated tests.
14. Start the application using the documented local setup process.

Stop after completing and verifying the backend. Angular frontend development and Dockerization will be separate collaborative stages.

## 11. Collaboration principles

Do not treat me as a passive recipient of generated code.

Help me understand:

- Why the architecture is structured this way.
- How data moves through the application.
- Why specific database constraints are needed.
- How the recommendation algorithm behaves.
- How failures and edge cases are handled.
- How to verify that the implementation is correct.

Challenge unnecessary complexity and propose simpler alternatives when appropriate.

**Start by inspecting the workspace and proposing the architecture, database schema, API contract, and incremental development plan. Wait for my approval before implementing anything.**
