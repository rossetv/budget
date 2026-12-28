// The next write to path gets no answer; kept says whether it reached the server all the same. Reads then wait
// until window.letRead_() is called.
export const loseAnswer = (page, path, kept) =>
  page.run(`{
    const real = window.fetch;
    const held = new Promise((done) => (window.letRead_ = done));
    window.fetch = async (address, options) => {
      const dry = String(options?.body).includes('"dry":true');
      if (address !== ${JSON.stringify(path)} || options?.method !== 'POST' || dry) return real(address, options);
      if (${kept}) await real(address, options);
      window.fetch = async (...args) => (await held, real(...args));
      throw new TypeError('lost');
    };
  }`);
