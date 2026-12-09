**Rajshahi University of Engineering & Technology (RUET)**

Department of Computer Science & Engineering

**3rd-Year Software Development Attachment**

*Independent AI Project Proposals*

**Submitted By**

Mahmudul Hasan Mahmud

Roll: 2203062

Department of Computer Science & Engineering (CSE), RUET

**Submitted To**

Md. Zahirul Islam

Assistant Professor

Department of Computer Science & Engineering, RUET

August 2026

# **Table of Contents**

**Introduction3**

**Project 1: Intelligent UI Component Analysis & Code Review Assistant4**

Problem Statement · AI Integration Layer · Tech Stack · Implementation Phases4

**Project 2: Automated Workflow & Progression Tracker7**

Problem Statement · AI Integration Layer · Tech Stack · Implementation Phases7

**Project 3: Intelligent Event & Client Intake Booking SaaS9**

Problem Statement · AI Integration Layer · Tech Stack · Implementation Phases9

**Comparative Summary12**

# **Introduction**

This document presents three independent, standalone software project proposals developed for the 3rd-Year Software Development Attachment programme in the Department of Computer Science & Engineering, RUET. Each proposal describes a self-contained system with its own problem statement, artificial intelligence (AI) integration layer, technology stack, and a phased implementation plan. Detailed scheduling and milestones are left to the supervising instructor's discretion.

The three proposed systems span distinct domains — developer tooling and code quality, agile project management with retrieval-augmented generation (RAG), and AI-driven client intake and scheduling for service businesses — and are not variations of a single codebase. Each may be pursued as an independent capstone-style project, with the AI integration layer forming the technical core of the work.

## **Common Objectives Across Proposals**

* Demonstrate practical, production-oriented integration of Large Language Models (LLMs) into full-stack web applications.

* Apply a consistent frontend approach using Vue 3, while pairing it with a domain-appropriate backend and AI service layer.

* Solve a clearly scoped, real-world problem suitable for an attachment/internship project.

* Follow sound software engineering practice: modular architecture, version control, automated testing, and containerised deployment.

# **Project 1: Intelligent UI Component Analysis & Code Review Assistant**

**Domain:** Developer Tools & Code Quality

**Tagline:** AI-powered accessibility, best-practice, and unit-test auditing for frontend components.

## **1\. Problem Statement**

Frontend teams working with component libraries built in Vue, SCSS, and TypeScript struggle to consistently enforce WCAG accessibility compliance and coding best practices as component libraries grow. Manual code review is time-consuming and reviewer-dependent, accessibility defects are frequently caught late (or not at all), and writing thorough unit tests is often deprioritised under delivery pressure. The result is inaccessible interfaces, accumulating technical debt, and inconsistent quality across a codebase.

## **2\. Core Concept**

A standalone web workspace where developers submit individual frontend components — Vue Single File Components, SCSS stylesheets, and TypeScript modules — and receive an automated, AI-generated audit covering WCAG 2.1 AA accessibility compliance, adherence to Vue/TypeScript best practices, and auto-generated unit test scaffolding. The workspace acts as an independent quality gate that can be used ad hoc or wired into a team's review workflow.

## **3\. AI Integration Layer**

Submitted components are parsed into a structured intermediate representation (template AST, style rules, and TypeScript symbols) by a Python microservice, which is then passed through an LLM-based code-parsing and reasoning pipeline. The pipeline performs three coordinated analyses and returns a structured, human-readable report:

* Accessibility analysis: detects missing ARIA attributes, insufficient colour contrast, absent keyboard navigation handling, and improper semantic markup, each mapped to the relevant WCAG 2.1 success criterion.

* Best-practice analysis: flags anti-patterns against the Vue 3 Composition API style guide and TypeScript conventions (e.g. prop typing gaps, reactivity misuse, unscoped styles), each with a severity rating and suggested fix.

* Test generation: produces Vitest/Jest unit test skeletons covering component props, emitted events, conditional rendering branches, and common edge cases, ready for the developer to refine.

* Explanation layer: every finding is accompanied by a plain-language rationale so junior developers can learn from the audit, not just fix the flagged line.

## **4\. Key Features**

* Drag-and-drop or paste-in workspace for Vue SFC, SCSS, and TypeScript files.

* AST-based static parsing pipeline that converts source code into a structured representation for the LLM.

* WCAG 2.1 AA compliance report with per-issue severity levels and remediation guidance.

* Best-practice audit scored against configurable Vue/TypeScript style rules.

* One-click generation of unit test skeletons for the submitted component.

* Exportable audit reports in PDF and HTML for sharing with a team or attaching to a pull request.

* Personal dashboard with audit history and trend tracking over time.

## **5\. Technology Stack**

| Layer | Technology |
| :---- | :---- |
| **Frontend** | Vue 3 (Composition API), TypeScript, SCSS, Pinia |
| **Backend API** | Node.js, Express.js — auth, file handling, report storage |
| **AI / Parsing Service** | Python, FastAPI, Vue SFC/AST parsers, LLM code-analysis pipeline |
| **Database** | PostgreSQL — users, submissions, audit history |
| **Testing Output** | Vitest / Jest generated test templates |
| **Deployment** | Docker, GitHub Actions CI/CD |

## **6\. Implementation Phases**

The work is organised into the following logical phases. Sequencing and scheduling will be finalised with the supervising instructor.

* **Phase 1 — Requirements & Architecture:** Requirement analysis, WCAG 2.1 guideline study, system architecture design, and UI/UX wireframes.

* **Phase 2 — Backend Foundation:** Express API scaffolding, authentication, and the database schema for submissions and reports.

* **Phase 3 — Code Parsing Pipeline:** Python/FastAPI microservice for AST-based parsing of Vue SFC, SCSS, and TypeScript input.

* **Phase 4 — AI Integration:** LLM pipeline integration for accessibility and best-practice analysis, including prompt design and evaluation.

* **Phase 5 — Test Generation Module:** Auto unit-test generation module (Vitest/Jest templates) and the plain-language explanation layer.

* **Phase 6 — Frontend Workspace:** Vue 3 upload interface, report visualisation dashboard, and audit history view.

* **Phase 7 — Integration & Refinement:** End-to-end integration testing, bug fixing, and performance optimisation.

* **Phase 8 — Documentation & Deployment:** Finalising documentation, deployment, and demonstration preparation.

## **7\. Expected Deliverables**

* Working web application with component upload, audit pipeline, and report dashboard.

* Documented REST API for the audit and test-generation services.

* Sample audit reports demonstrating WCAG, best-practice, and test-generation output.

* Technical documentation and deployment guide.

# **Project 2: Automated Workflow & Progression Tracker**

**Domain:** Agile Project Management & RAG Tooling

**Tagline:** RAG-powered decomposition of technical PRDs into structured, dependency-aware task plans.

## **1\. Problem Statement**

Agile teams routinely receive high-level Product Requirement Documents (PRDs) that must be manually broken down into actionable tasks, subtasks, priorities, and dependencies before a sprint can begin. This triage is time-consuming, varies significantly between project managers, and frequently overlooks cross-task dependencies — slowing sprint planning, especially for teams juggling several concurrent technical initiatives.

## **2\. Core Concept**

A standalone project management platform that ingests high-level technical PRDs and uses a Retrieval-Augmented Generation (RAG) pipeline to automatically decompose them into structured tasks, priorities, and dependency flows. Generated tasks remain traceable back to the exact PRD section that produced them, and the platform provides a full Kanban-style board for managing the resulting sprint plan.

## **3\. AI Integration Layer**

Uploaded PRDs (PDF, Markdown, or DOCX) are chunked and embedded into a vector database, forming a searchable knowledge base for each project. A RAG-orchestrated LLM then retrieves the relevant PRD passages for each candidate work item and generates a structured breakdown:

* Task extraction: the LLM identifies discrete units of work from the PRD and generates titles, descriptions, and acceptance criteria, each linked back to its source passage for traceability.

* Dependency inference: relationships between tasks (blocking, sequential, parallel) are inferred from the PRD narrative and represented as a dependency graph.

* Priority and effort scoring: tasks are ranked using signals such as technical complexity language, stated business impact, and dependency position in the graph.

* Incremental re-ingestion: when a PRD is updated, only the changed sections are re-embedded and re-processed, and the task board is updated with a clear diff rather than a full regeneration.

## **4\. Key Features**

* PRD ingestion pipeline supporting PDF, Markdown, and DOCX documents.

* Vector-database-backed semantic search across the full PRD corpus for a project.

* Automatic generation of tasks and subtasks with direct references to source PRD sections.

* Interactive dependency graph visualisation showing blocking and sequential relationships.

* Drag-and-drop Kanban board built with Vue 3 and Pinia for sprint execution.

* AI-suggested priority and effort estimates that a project manager can accept or override.

* Team assignment, sprint grouping, and progress-tracking views.

## **5\. Technology Stack**

| Layer | Technology |
| :---- | :---- |
| **Frontend** | Vue 3, Pinia (state management), Vue Router, drag-and-drop board components |
| **Backend API** | Node.js, Express.js — REST \+ WebSocket for real-time board updates |
| **AI / RAG Layer** | Vector database (e.g. Chroma / Weaviate / Pinecone), LangChain-style RAG orchestration |
| **LLM Provider** | OpenAI API (cloud) with Ollama local-model fallback for offline/dev use |
| **Database** | PostgreSQL — projects, tasks, users, dependency metadata |
| **Deployment** | Docker, CI/CD pipeline |

## **6\. Implementation Phases**

The work is organised into the following logical phases. Sequencing and scheduling will be finalised with the supervising instructor.

* **Phase 1 — Requirements & Architecture:** Requirement analysis, RAG architecture design, PRD-format research, and wireframes.

* **Phase 2 — Backend Foundation:** Express API scaffolding, PostgreSQL schema for projects/tasks, and authentication.

* **Phase 3 — RAG Pipeline:** PRD ingestion, chunking strategy, embedding generation, and vector-store setup.

* **Phase 4 — AI Task Generation:** LLM-driven task generation, dependency inference, and priority/effort scoring logic.

* **Phase 5 — Frontend Board:** Vue 3 PRD upload flow and Kanban board wired to the Pinia store.

* **Phase 6 — Dependency Visualisation:** Dependency graph visualisation component and real-time board updates via WebSocket.

* **Phase 7 — Integration & Refinement:** Integration testing and iterative refinement of RAG retrieval accuracy.

* **Phase 8 — Documentation & Deployment:** Finalising documentation, deployment, and demonstration preparation.

## **7\. Expected Deliverables**

* Working platform covering PRD ingestion, RAG-based task generation, and sprint board management.

* Vector-store-backed retrieval pipeline with measurable retrieval accuracy on sample PRDs.

* Dependency graph visualisation and exportable sprint plans.

* Technical documentation and deployment guide.

# **Project 3: Intelligent Event & Client Intake Booking SaaS**

**Domain:** Automated Scheduling & Client Onboarding SaaS

**Tagline:** A conversational AI intake agent that scopes, estimates, and books client work automatically.

## **1\. Problem Statement**

Service-based businesses — agencies, consultancies, and freelance studios — spend significant staff time manually triaging inbound client enquiries: clarifying project scope, estimating time and cost, and scheduling a consultation. This manual intake process is slow, inconsistent across staff, and does not scale when multiple leads arrive simultaneously, often resulting in delayed responses and lost business.

## **2\. Core Concept**

A multi-tenant booking SaaS in which each client business embeds a conversational AI widget on its own site. Prospective clients describe their project needs in natural language to the agent, which elicits the necessary detail, produces an automated time-and-scope estimate, and books a service appointment directly into the business's calendar — with human hand-off available for complex or ambiguous cases.

## **3\. AI Integration Layer**

A LangChain-based agent executor, served from a Python/FastAPI backend, drives a structured multi-turn conversation with the prospective client and has access to a set of callable tools scoped to the business's tenant:

* Requirement elicitation: the agent asks targeted follow-up questions to convert a vague enquiry into a structured requirement set (project type, scale, constraints, timeline expectations).

* Estimation tool-calling: the agent queries the tenant's historical project and pricing data to generate a defensible time-and-cost estimate, rather than hallucinating a figure.

* Calendar tool-calling: the agent checks the tenant's real-time availability and proposes concrete appointment slots, confirming the booking once the client selects one.

* Conversation state management and hand-off: multi-turn context is preserved throughout the session, with automatic escalation to a human staff member when the request falls outside the agent's confidence threshold.

## **4\. Key Features**

* Embeddable Vue 3 chat widget that any tenant business can drop into its own website.

* Multi-tenant architecture with isolated configuration, pricing rules, and branding per business.

* LangChain agent executor performing requirement elicitation, estimation, and booking via tool-calling.

* Automated scope, timeline, and cost estimation engine grounded in tenant-specific historical data.

* Calendar integration for real-time availability checking and appointment confirmation.

* Admin dashboard for business owners covering leads, bookings, and agent configuration.

* Automated email/SMS confirmation and reminder notifications.

## **5\. Technology Stack**

| Layer | Technology |
| :---- | :---- |
| **Frontend Widget** | Vue 3 (embeddable widget build), TypeScript |
| **Backend API** | Node.js, Express.js — tenant management, bookings, authentication |
| **AI Agent Service** | Python, FastAPI, LangChain agent executor with tool-calling |
| **LLM Provider** | OpenAI API / configurable LLM backend |
| **Database** | MySQL — multi-tenant schema for tenants, leads, bookings, pricing rules |
| **Deployment** | Docker, CI/CD pipeline |

## **6\. Implementation Phases**

The work is organised into the following logical phases. Sequencing and scheduling will be finalised with the supervising instructor.

* **Phase 1 — Requirements & Architecture:** Requirement analysis, multi-tenant architecture design, and conversational flow design.

* **Phase 2 — Backend Foundation:** Express API scaffolding, MySQL multi-tenant schema, and tenant authentication/configuration.

* **Phase 3 — Conversational Agent:** LangChain agent executor: conversational intake logic and tool integration for pricing/estimation.

* **Phase 4 — Scheduling Integration:** Calendar and scheduling integration, plus appointment booking and confirmation logic.

* **Phase 5 — Embeddable Widget:** Vue 3 embeddable chat widget development and cross-site integration testing.

* **Phase 6 — Admin Dashboard:** Admin dashboard covering leads, bookings, and per-tenant agent configuration.

* **Phase 7 — Notifications & Isolation Testing:** Email/SMS notification system and multi-tenant isolation testing.

* **Phase 8 — Integration & Refinement:** End-to-end integration testing and iterative refinement of agent conversation quality.

* **Phase 9 — Documentation & Deployment:** Finalising documentation, deployment, and demonstration preparation.

## **7\. Expected Deliverables**

* Working multi-tenant SaaS with embeddable widget, agent backend, and admin dashboard.

* Documented tool-calling interface for estimation and calendar integration.

* Sample tenant configuration demonstrating end-to-end intake-to-booking flow.

* Technical documentation and deployment guide.

# **Comparative Summary**

Although the three proposals share a common Vue 3 frontend approach and a strong emphasis on AI integration, each targets a distinct domain, user base, and technical challenge, and each is intended to be built and delivered as an entirely independent system.

| Aspect | Project 1 | Project 2 | Project 3 |
| :---- | :---- | :---- | :---- |
| **Domain** | Developer Tools & Code Quality | Agile PM & RAG Tooling | Scheduling & Client Onboarding SaaS |
| **Primary AI Technique** | LLM code-parsing pipeline | Retrieval-Augmented Generation (RAG) | LangChain conversational agent \+ tool-calling |
| **End User** | Frontend developers / QA reviewers | Project managers / agile teams | Prospective clients & service business owners |
| **Backend / AI Service** | Node.js \+ Python FastAPI | Node.js \+ Vector DB \+ LLM API | Node.js \+ Python FastAPI (LangChain) |
| **Data Store** | PostgreSQL | PostgreSQL \+ Vector DB | MySQL (multi-tenant) |

Each proposal is designed to be selected and executed independently; the three systems do not share a codebase, database, or deployment target, and any one of them constitutes a complete, self-contained attachment project.