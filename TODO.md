# Countnumbas: what's next

## Now: idle auto-lock + data import

### Auto-lock after 5 minutes idle

The session cookie currently lives 30 days with no activity check, so an
unattended browser stays unlocked indefinitely. Two layers are needed:

- [ ] Idle deadline on the session: every authenticated request extends it; a
      gap longer than the timeout ends the session.
- [ ] Dropping the encryption key on lock, so "locked" means the data is sealed
      in memory too, not just a UI state. A wrong password must then be refused
      by the key check rather than the session.
- [ ] Timeout configurable by flag, defaulting to 5 minutes.
- [ ] UI shows the unlock screen when a request returns 401.
- [ ] Tests: idleness expires, activity extends, lock seals the store.

### Import data

Export exists; there is no way back in. The risk is destruction, so:

- [ ] `POST /api/import` validating the payload before it can replace anything.
- [ ] A backup of the current ledger written to disk first, named by timestamp.
- [ ] Refuse to import while locked (the key is needed to seal the result).
- [ ] Settings UI: file picker, a summary of what is about to be replaced, and an
      explicit confirmation.
- [ ] Tests: valid import replaces, invalid is refused without touching the
      ledger, backup is written.

## Deliberately not building

Bank feeds, payroll, multi-user permissions, jurisdiction-specific compliance.
