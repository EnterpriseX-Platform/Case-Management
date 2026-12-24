// What the entries of the audit trail are called, for people.
import { t } from "./i18n.ts";

const ACTIONS: Record<string, string> = {
  "case.start": "Opened a case", "case.view": "Opened a case to read it", "case.print": "Opened the forms of a case to print them", "case.move": "Moved a step", "case.skip": "Skipped a step", "step.skip": "Skipped a step", "case.cancel": "Cancelled a case",
  "case.vars": "Corrected case data", "case.migrate": "Moved a case to a new version", "case.relate": "Linked a case", "case.unrelate": "Unlinked a case",
  "case.hold": "Put a case on legal hold", "case.release": "Ended the legal hold", "case.erase": "Destroyed the data of a case",
  "work.claim": "Took work", "work.complete": "Sent a step", "work.reassign": "Gave work to somebody else", "work.release": "Gave work back", "work.sendback": "Sent work back", "work.point": "Marked a point to correct", "case.talk": "Wrote in the discussion", "case.untalk": "Deleted a message in the discussion", "work.take": "Took work over", "work.bulk.": "Acted on several items",
  "extra.add": "Added a task", "extra.done": "Finished an added task", "extra.back": "Took an added task back", "extra.free": "The case does not wait for a task any more",
  "case.reopen": "Opened a closed case again", "case.child": "A sub-case was opened or closed again", "case.earlier": "The earlier case was opened again", "model.reopen": "Changed how closed cases are opened again",
  "clock.save": "Changed when cases are opened by the clock", "clock.run": "Opened cases by the clock", "clock.again": "Tried again to open a case", "clock.leave": "Left out a case of the clock", "clock.try": "Tried out a rule of the clock",
  "field.view": "Looked at a protected value", "denied": "Refused",
  "file.upload": "Added a file", "file.delete": "Deleted a file", "file.class": "Changed who a file is for", "file.preview": "Looked at a file", "file.download": "Took a copy of a file", "file.damaged": "Found a damaged file", "file.infected": "Refused a file with a virus",
  "consent.give": "Gave consent", "consent.refuse": "Refused consent", "consent.withdraw": "Took consent back", "consent.applied": "Put values away after consent was taken back", "consent.restored": "Brought values back after consent",
  "notice.ack": "Confirmed the privacy notice", "notice.save": "Changed the privacy notice", "purpose.save": "Changed the register of purposes", "privacy.ask": "Asked about personal data", "privacy.step": "Acted on a request or breach", "mydata.export": "Took a copy of own data",
  "retention.save": "Changed how long cases are kept", "destroy.ask": "Asked to destroy data", "destroy.approve": "Approved destroying data", "destroy.refuse": "Refused destroying data", "destroy.done": "Finished destroying data",
  "export.audit": "Exported the audit trail", "export.cases": "Exported cases", "export.dashboard": "Exported a dashboard", "export.ropa": "Exported the record of processing", "audit.check": "Checked the audit trail", "traffic.search": "Looked at the traffic data", "traffic.check": "Checked the traffic data", "export.traffic": "Exported the traffic data",
  "letter.issue": "Issued a letter", "letter.open": "Opened a letter", "letter.end": "Withdrew a letter", "app.review": "Reviewed who may use an app", "app.access.end": "Access to an app ended by its date", "service.add": "Let another system into an app", "service.revoke": "Ended the access of another system", "app.create": "Created an app", "app.save": "Changed an app", "app.adopt": "Took in a micro app", "app.request": "Asked to publish an app", "app.publish": "Published an app", "app.refuse": "Refused a release", "app.back": "Went back to an earlier release", "app.delete": "Deleted an app", "app.export": "Exported an app",
  "app.domain.add": "Wrote down a domain for a site", "app.domain.remove": "Took a domain off a site", "app.domain.proven": "Proved a domain of a site", "app.domain.lost": "Did not find the proof of a domain any more", "app.domain.off": "Switched off a domain of a site",
  "outside.create": "Made an account on a site", "outside.active": "Closed or opened an account of the public", "outside.name": "Changed the name of an own account", "outside.claim": "Took a request into an own account",
  "calendar.save": "Changed a calendar", "calendar.delete": "Deleted a calendar", "calendar.copy": "Copied activities to the next year", "calendar.import": "Read activities from Excel", "calendar.export": "Exported a calendar", "activity.save": "Changed an activity", "activity.delete": "Deleted an activity",
  "dataset.read": "Read a data set", "dataset.open": "Opened a data set to everybody", "dataset.close": "Took an open data set back",
  "news.save": "Changed news", "news.ack": "Confirmed news",
  "process.create": "Created a micro app", "process.update": "Changed a micro app", "model.continue": "Changed how a case begins from an earlier one", "model.title": "Changed where the title of a case comes from", "model.offers": "Changed the kinds of request", "process.number": "Changed the form of the case numbers", "case.number": "Gave the case its number", "rounds.save": "Changed the rounds for new cases", "version.create": "Created a version", "version.update": "Changed a version", "version.reject": "Returned a version", "model.update": "Changed case data fields", "lifecycle.save": "Changed the flow", "bindings.update": "Changed the steps",
  "form.save": "Changed a form", "formpart.save": "Saved a reusable section", "formpart.delete": "Deleted a reusable section", "screen.save": "Changed a screen", "dashboard.save": "Changed a dashboard", "dashboard.delete": "Deleted a dashboard", "report.save": "Changed a report", "report.delete": "Deleted a report", "report.draft": "Changed the draft of a report", "report.publish": "Published a report", "report.drop": "Threw away the draft of a report", "export.report": "Exported a report", "view.save": "Changed a work view", "view.delete": "Deleted a work view", "places.pin": "Pinned an entry or a case", "places.unpin": "Unpinned an entry or a case", "migration.begin": "Began a version migration", "migration.run": "Ran a version migration",
  "access.save": "Changed access rules", "access.delete": "Deleted an access rule", "access.fields": "Changed field access", "access.systemroles": "Changed system rights", "access.rolenames": "Changed the names of roles",
  "user.create": "Created a user", "user.update": "Changed a user", "user.roles": "Changed roles", "user.email.request": "Asked to change an e-mail address", "user.email.change": "Changed an e-mail address", "user.external.reset": "Reset an outside sign-in", "orguser.update": "Changed a user of an organisation",
  "password.change": "Changed own password", "password.set": "Set a password", "mfa.enrol": "Set up a second factor", "mfa.remove": "Removed a second factor", "mfa.reset": "Reset a second factor", "mfa.email": "Changed codes by e-mail", "mfa.recovery": "Made recovery codes",
  "org.save": "Changed an organisation", "org.delete": "Deleted an organisation", "org.import": "Imported organisations", "org.settings": "Changed organisation settings", "queue.save": "Changed a queue", "assignrule.save": "Changed work distribution", "assignrule.delete": "Deleted work distribution", "assignrule.order": "Changed the order of work distribution",
  "security.settings": "Changed sign-in security", "signup.settings": "Changed sign-up", "settings.update": "Changed settings", "settings.attributes": "Changed person attributes", "theme.save": "Changed the theme", "evidence.answer": "Answered a line of the evidence", "evidence.list": "Read in the list of a standard", "export.evidence": "Exported the evidence", "backup.drill": "Practised restoring the backup", "system.hold": "Held calls, mail and deadlines", "system.release": "Let calls, mail and deadlines run again", "mail.save": "Changed the e-mail settings", "theme.times": "Changed the look for some days", "webhook.save": "Changed a webhook", "webhook.delete": "Deleted a webhook",
  "module.begin": "Began with a base module", "module.add": "Brought in a base module", "tenant.create": "Created an organisation", "tenant.active": "Suspended or resumed an organisation",
  "runtime.log": "Opened a log of the system", "runtime.rollback": "Began to take a part of the system back to an earlier version", "runtime.rollback.done": "Took a part of the system back to an earlier version", "runtime.rollback.failed": "Could not take a part of the system back to an earlier version",
  "runtime.restart": "Began to restart a part of the system", "runtime.restart.done": "Restarted a part of the system", "runtime.restart.failed": "Could not restart a part of the system",
  "runtime.scale": "Began to change the number of copies of a part of the system", "runtime.scale.done": "Changed the number of copies of a part of the system", "runtime.scale.failed": "Could not change the number of copies of a part of the system",
};

export function actionName(a: string): string {
  if (a.startsWith("work.bulk.")) return t(ACTIONS["work.bulk."]);
  if (a.startsWith("action.")) return t("Did an action on a case");
  if (a.startsWith("version.") && !ACTIONS[a]) return t("Changed a version");
  return t(ACTIONS[a] ?? a);
}

/** Groups people look for, and what the names of their entries begin with. */
export const AUDIT_GROUPS: [string, string][] = [["case.", "Cases"], ["work.", "Work steps"], ["extra.", "Added tasks"], ["clock.", "Opened by the clock"], ["file.", "Files"], ["consent.", "Consent"], ["destroy.", "Destroying data"], ["export.", "Exports"], ["access.", "Access"],
  ["user.", "Users"], ["app.", "Apps"], ["version.", "Versions"], ["news.", "News"], ["field.", "Protected values"]];

/** What changed: [field, before, after]; before is undefined when it is not known. */
export function changes(d?: Record<string, unknown>): { key: string; from?: unknown; to?: unknown; was: boolean }[] {
  const now = (d?.data ?? {}) as Record<string, unknown>, was = (d?.before ?? {}) as Record<string, unknown>;
  if (typeof now !== "object" || typeof was !== "object") return [];
  return [...new Set([...Object.keys(was), ...Object.keys(now)])]
    .filter((k) => !(k in was) || !(k in now) || JSON.stringify(was[k]) !== JSON.stringify(now[k]))
    .map((k) => ({ key: k, from: was[k], to: now[k], was: k in was }));
}
