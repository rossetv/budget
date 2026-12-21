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
  const url = typeof want === "string" && want.startsWith("/") && !want.startsWith("//") ? want : "/";
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((open) => {
      const here = open.find((c) => c.url.startsWith(self.location.origin));
      if (here) return here.navigate(url).then((c) => (c || here).focus());
      return self.clients.openWindow(url);
    }),
  );
});
