const assert = require('node:assert/strict');
const {hydrateProgress}=require('./progress-sync.js');
(async()=>{
 const results = [
 ...[821,821,822,823,824,826].map(level=>({level,won:true,objectives:1,rules_version:4,time:8,stars:1,score:900})),
 {level:825,won:true,objectives:1,rules_version:2,time:8,stars:1,score:900},
 {level:1,won:true,objectives:1,rules_version:2,time:8,stars:1,score:900}
 ];
 const get=(page)=>({items:page===1?results:[],totalPages:1});
 const local={training_verified:{825:true},levels:{},training_trials:{825:{best:4}}};
 const {progress}=await hydrateProgress(get,local);
 assert.equal(progress.training_verified[825],undefined);
 assert.equal(Object.keys(progress.training_verified).length,5);
 assert.equal(Object.keys(progress.levels).length,1);
 assert.equal(progress.training_trials[825].best,4);
 results.push({level:825,won:true,objectives:1,rules_version:4,time:8});
 const second=await hydrateProgress(get,progress);
 assert.equal(Object.keys(second.progress.training_verified).length,6);
 console.log('training account recovery: duplicate, forged local proof, stale version and campaign separation passed');
})().catch(err=>{console.error(err);process.exit(1)});
