"use strict";

self.addEventListener("push", (event) => {
  let note = {};
  try {
    note = event.data ? event.data.json() : {};
  } catch {
    note = {};
  }
  event.waitUntil(
    self.registration.showNotification(note.title || "budget", {
      body: note.body || "",
      icon: "/static/icon-192.png",
      // The same alert sent again replaces the one on show instead of stacking.
      ...(note.topic ? { tag: String(note.topic) } : {}),
      data: { url: typeof note.url === "string" ? note.url : "/#/" },
    }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const want = event.notification.data && event.notification.data.url;
  let url = "/#/";
  try {
    if (typeof want !== "string") throw new Error("no address");
    const u = new URL(want, self.location.origin);
    if (u.origin === self.location.origin) url = u.href;
  } catch {
    url = "/#/";
  }
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((open) => {
      // The open app is told where to go rather than loaded anew, so that it can ask about what is not saved.
      const here = open.find((c) => new URL(c.url).pathname === "/");
      if (!here) return self.clients.openWindow(url);
      here.postMessage({ open: url });
      return here.focus().catch(() => self.clients.openWindow(url));
    }),
  );
});
