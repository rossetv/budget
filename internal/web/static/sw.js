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
      data: { url: note.url || "/" },
    }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const want = event.notification.data && event.notification.data.url;
  let url = "/";
  try {
    if (typeof want !== "string") throw new Error("no address");
    const u = new URL(want, self.location.origin);
    if (u.origin === self.location.origin) url = u.href;
  } catch {
    url = "/";
  }
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((open) => {
      const here = open.find((c) => c.url.startsWith(self.location.origin + "/"));
      // A window this worker does not control cannot be navigated, so the tap opens one instead.
      if (here) return here.focus().then((c) => c.navigate(url)).catch(() => self.clients.openWindow(url));
      return self.clients.openWindow(url);
    }),
  );
});
