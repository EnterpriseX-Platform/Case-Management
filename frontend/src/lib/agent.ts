// The browser and the device a person used, in the words they know.
const BROWSER: [RegExp, string][] = [[/Edg\//, "Edge"], [/OPR\//, "Opera"], [/SamsungBrowser/, "Samsung Internet"], [/Line\//, "LINE"], [/FxiOS|Firefox\//, "Firefox"], [/CriOS|Chrome\//, "Chrome"], [/Version\/.*Safari/, "Safari"]];
const DEVICE: [RegExp, string][] = [[/iPhone/, "iPhone"], [/iPad/, "iPad"], [/Android/, "Android"], [/Windows/, "Windows"], [/Mac OS X/, "Mac"], [/CrOS/, "Chromebook"], [/Linux/, "Linux"]];

/** "Chrome, Windows"; what is not a browser by its own first word. */
export function browserOf(agent?: string): string {
  if (!agent) return "-";
  const b = BROWSER.find(([r]) => r.test(agent))?.[1], d = DEVICE.find(([r]) => r.test(agent))?.[1];
  return [b, d].filter(Boolean).join(", ") || agent.split(/[\s/]/)[0].slice(0, 40);
}
