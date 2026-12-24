// The low-code parts and what each may build on. A part never knows the system
// it stands in; see packages/README.md.
export const PARTS = {
  core: { about: "Texts, conditions, formulas, choices and the connection to the system around", needs: [] },
  ui: { about: "Fields, dialogs, pickers and other small controls", needs: ["core"] },
  forms: { about: "Forms: drawing, filling in, tables, scores, files, printing", needs: ["core", "ui"] },
  dashboards: { about: "Dashboards: charts, tables, filters, the editor of a panel", needs: ["core", "ui"] },
  tables: { about: "Lists of records with columns a person chooses", needs: ["core", "ui"] },
  flow: { about: "Process drawings: show and edit BPMN, points and groups", needs: ["core", "ui"], also: { "bpmn-js": "^18.33.1", "bpmn-auto-layout": "^1.3.0", "diagram-js": "^", "diagram-js-minimap": "^5.3.0", "tiny-svg": "^" } },
  data: { about: "Records of other systems: list, form, button", needs: ["core", "ui", "forms"] },
  look: { about: "The look of an application: colours, type, shapes, live preview", needs: ["core", "ui"] },
};
