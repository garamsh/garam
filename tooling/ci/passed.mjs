// Answers whether the check workflows named have passed a commit, each by
// its gate, from the runs GitHub keeps of it. It exits 0 where every one
// has and 1 where one has not, naming what it read; an answer GitHub did
// not give is 1 too, and a wrong argument 2.
//
//   node tooling/ci/passed.mjs queue <sha> <workflow>...   dev's merge
//     queue passed it, so a push that lands it has nothing left to read.
//     Every change queued before it passed as well, since the queue
//     merges no group holding one that did not.
//   node tooling/ci/passed.mjs whole <sha> <workflow>...   the whole set
//     passed on it, in a run that selected every module: in dev's merge
//     queue, on dev itself, or by hand.
//   node tooling/ci/passed.mjs taken <sha> <workflow>...   the whole set
//     ran on it to its end, passed or failed.
//
// A run counts by its jobs and not by its own conclusion, which GitHub
// writes after the queue has merged on the gate. Each event counts from
// its own branch alone: another branch's queue, goal/**'s among them,
// and a pull request's run count for nothing.
//
// GITHUB_REPOSITORY names the repository, GITHUB_API_URL GitHub's API,
// and GH_TOKEN needs to read the repository's actions.
import process from "node:process";

const everyModule = "every module is selected";
const gates = { "ci.yml": "ci-ok", "bot-ci.yml": "bot-ok" };
const fromDev = {
  merge_group: (run) =>
    (run.head_branch ?? "").startsWith("gh-readonly-queue/dev/"),
  push: (run) => run.head_branch === "dev",
  schedule: (run) => run.head_branch === "dev",
  workflow_dispatch: () => true,
};
const everyEvent = Object.keys(fromDev);
const questions = {
  queue: { events: ["merge_group"], passed: gatePassed },
  whole: {
    events: everyEvent,
    passed: (jobs, gate) => gatePassed(jobs, gate) && tookEveryModule(jobs),
  },
  taken: {
    events: everyEvent,
    passed: (jobs, gate) =>
      tookEveryModule(jobs) &&
      jobs.some(
        (job) =>
          job.name === gate && ["success", "failure"].includes(job.conclusion),
      ),
  },
};

function tookEveryModule(jobs) {
  return jobs.some((job) => (job.steps ?? []).some(succeeded(everyModule)));
}

function succeeded(name) {
  return (it) => it.name === name && it.conclusion === "success";
}

function gatePassed(jobs, gate) {
  return jobs.some(succeeded(gate));
}

const {
  GITHUB_API_URL = "https://api.github.com",
  GITHUB_REPOSITORY,
  GH_TOKEN,
} = process.env;

async function get(path) {
  const answer = await fetch(
    `${GITHUB_API_URL}/repos/${GITHUB_REPOSITORY}/actions/${path}`,
    {
      headers: {
        accept: "application/vnd.github+json",
        authorization: `Bearer ${GH_TOKEN}`,
      },
      signal: AbortSignal.timeout(30_000),
    },
  );
  if (!answer.ok)
    throw new Error(`GitHub answered ${answer.status} for ${path}`);
  return answer.json();
}

// The runs are filtered here: `status=success` on the list left a passed
// run out for over an hour.
async function passingRun(question, sha, workflow) {
  const { workflow_runs: runs } = await get(
    `workflows/${workflow}/runs?head_sha=${sha}&per_page=100`,
  );
  for (const run of runs) {
    if (
      run.head_sha !== sha ||
      !question.events.includes(run.event) ||
      !fromDev[run.event](run)
    )
      continue;
    const { jobs } = await get(`runs/${run.id}/jobs?per_page=100`);
    if (question.passed(jobs, gates[workflow])) return run;
    console.log(`passed: run ${run.id} (${run.event}) is no pass that counts`);
  }
  return undefined;
}

const [name, sha, ...workflows] = process.argv.slice(2);
if (
  !Object.hasOwn(questions, name ?? "") ||
  !/^[0-9a-f]{40}$/.test(sha ?? "") ||
  workflows.length === 0 ||
  !workflows.every((workflow) => Object.hasOwn(gates, workflow)) ||
  !GITHUB_REPOSITORY ||
  !GH_TOKEN
) {
  console.error(
    "passed: usage: node tooling/ci/passed.mjs queue|whole|taken <commit sha> <workflow>..., with GITHUB_REPOSITORY and GH_TOKEN set",
  );
  process.exit(2);
}
try {
  for (const workflow of workflows) {
    const run = await passingRun(questions[name], sha, workflow);
    console.log(
      run
        ? `passed: run ${run.id} of ${workflow} (${run.event}) passed ${sha}`
        : `passed: no run of ${workflow} passed ${sha} (${name})`,
    );
    if (!run) process.exitCode = 1;
  }
} catch (error) {
  console.error(`passed: ${error.message}`);
  process.exitCode = 1;
}
