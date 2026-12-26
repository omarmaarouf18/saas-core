# Worklog: PROFILE-DOCS — the app knows which documents are uploaded

## Task and scope
- Task ID: PROFILE-DOCS (issue #16, second item: the `GetUser` document gap from security pass A6)
- Paths: `services/auth-service/internal/handlers/`

## Problem
The verification page reads `id_front_doc`, `id_back_doc`, `selfie_doc` and `business_proof_doc` from
`GET /auth/user`, but the server never sent them. The app reloads the profile after every upload, so a
document just uploaded still showed as needed.

## Decisions taken
- The four fields are sent to the user themselves, only when the document exists, as `uploaded.jpg` or
  `uploaded.pdf`. The app reads presence and the `.pdf` ending, so installed versions work as they are.
- The storage key is not sent. Internal services do not get the fields.

## Verification
- `TestGetUser_ReportsUploadedDocumentsWithoutTheirKeys`.
- `make check`: see the pull request.

## Unverified
- Not tried on a phone.

## Open questions
- none
