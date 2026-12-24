// Rebuild the campaign summary on a new device from the account's saved runs.
// hm_runs is append-only; merge keeps the best result while preserving fields
// that are still local-only (labels, expedition bonuses, etc.).
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  root.HMProgressSync = api;
})(globalThis, function () {
  function cloneProgress(value) {
    let progress = value;
    if (typeof value === 'string') {
      try { progress = JSON.parse(value); } catch { progress = null; }
    }
    if (!progress || typeof progress !== 'object' || Array.isArray(progress)) progress = {};
    progress = JSON.parse(JSON.stringify(progress));
    if (!progress.levels || typeof progress.levels !== 'object' || Array.isArray(progress.levels)) progress.levels = {};
    if (!progress.labels || typeof progress.labels !== 'object' || Array.isArray(progress.labels)) progress.labels = {};
    return progress;
  }

  // Three independent star objectives: Finish=1, Goal=2, Par=4. Runs made
  // before rules_version 2 stored only a coupled star count; map those stars
  // to their equivalent bits. A missing/invalid bit mask on a current run is
  // not replaced by stars, because the same star count can now mean different
  // objectives.
  const legacyBits = (stars) => stars >= 3 ? 7 : stars >= 2 ? 3 : stars >= 1 ? 1 : 0;
  const bitCount = (bits) => ((bits & 1) ? 1 : 0) + ((bits & 2) ? 1 : 0) + ((bits & 4) ? 1 : 0);
  function runBits(run) {
    const version = Number(run.rules_version) || 0;
    const bits = (Number(run.objectives) || 0) & 7;
    return version >= 2 ? bits : legacyBits(Number(run.stars) || 0);
  }
  async function hydrateProgress(fetchPage, localProgress) {
    const progress = cloneProgress(localProgress);
    const before = JSON.stringify(progress);
    // Migrate local legacy saves the same way Go's LoadProgress does.
    if ((Number(progress.rules_version) || 0) < 2) {
      for (const level of Object.values(progress.levels)) {
        if (!level || typeof level !== 'object') continue;
        const bits = (Number(level.objectives) || 0) & 7;
        if (bits === 0 && (Number(level.stars) || 0) > 0) {
          level.objectives = legacyBits(Number(level.stars) || 0);
          level.stars = Math.max(Number(level.stars) || 0, bitCount(level.objectives));
        }
      }
    }
    progress.training_verified = {};
    progress.training_trials = progress.training_trials || {};
    let page = 1;
    let totalPages = 1;
    do {
      const response = await fetchPage(page, 500);
      const records = response && Array.isArray(response.items) ? response.items : [];
      totalPages = Math.max(1, Number(response && response.totalPages) || 1);
      for (const run of records) {
        const level = Number(run.level);
        if (!Number.isInteger(level) || level < 1 || run.won !== true) continue;
        const key = String(level);
        if (level >= 821 && level <= 826) {
          if (Number(run.rules_version) === 4 && (runBits(run) & 1)) {
            progress.training_verified[key] = true;
            const previous = progress.training_trials[key] || {};
            const time = Number(run.time);
            if (time > 0) progress.training_trials[key] = {...previous,best: previous.best > 0 ? Math.min(previous.best,time) : time};
          }
          delete progress.levels[key];
          continue;
        }
        const current = progress.levels[key] && typeof progress.levels[key] === 'object'
          ? progress.levels[key] : {};
        const time = Number(run.time) || 0;
        const score = Number(run.score) || 0;
        const bits = ((Number(current.objectives) || 0) & 7) | runBits(run);
        const stars = Math.max(Number(current.stars) || 0, Number(run.stars) || 0, bitCount(bits));
        current.objectives = bits;
        current.stars = stars;
        if (stars > 0 && time > 0 && (!(Number(current.best) > 0) || time < Number(current.best))) current.best = time;
        if (score > (Number(current.score) || 0)) current.score = score;
        progress.levels[key] = current;
      }
      if (records.length === 0) break;
      page++;
    } while (page <= totalPages);

    return { progress, changed: JSON.stringify(progress) !== before };
  }

  return { hydrateProgress };
});
