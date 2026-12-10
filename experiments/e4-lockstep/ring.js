// ring.js is the JavaScript ring floret for E4. It behaves exactly like testdata/ring: pass a hop counter to the next node.
const readline = require('readline');

// The hop limit comes from the command line, like -hops for the Go floret.
const maxHops = Number(process.argv[2] || 9);
let self = '';
let next = '';

const rl = readline.createInterface({ input: process.stdin });
rl.on('line', (line) => {
  const ev = JSON.parse(line);
  let reply;
  if (ev.type === 'init') {
    // Same ring as the Go floret: every node in sorted order, each sends to the one after it.
    self = ev.node;
    const all = [...ev.peers, self].sort();
    next = all[(all.indexOf(self) + 1) % all.length];
    reply = { type: 'done', protocol: 1 };
    if (self === all[0]) {
      reply.set_timers = [{ id: 'start', after: 1 }];
    }
  } else if (ev.type === 'timer') {
    reply = { type: 'done', send: [{ to: next, body: { hop: 1 } }] };
  } else if (ev.type === 'message') {
    const hop = ev.body.hop;
    reply = { type: 'done', log: [`hop=${hop}`] };
    if (hop < maxHops) {
      reply.send = [{ to: next, body: { hop: hop + 1 } }];
    }
  } else {
    // PROTOCOL.md rule 9: an unknown event type means stderr and a nonzero exit.
    process.stderr.write(`ring.js: unknown event type ${ev.type}\n`);
    process.exit(2);
  }
  process.stdout.write(JSON.stringify(reply) + '\n');
});
