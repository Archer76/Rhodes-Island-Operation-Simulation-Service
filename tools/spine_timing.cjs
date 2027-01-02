/* Read one base64 skeleton per line. No texture or mesh rendering is needed. */
const readline = require("node:readline");
const { pathToFileURL } = require("node:url");
const path = require("node:path");
const { createRequire } = require("node:module");
const local = createRequire(path.resolve(process.argv[2], "package.json"));

async function timing(bytes) {
    const offset = 1 + Math.max(bytes[0], 1);
    let version = bytes.toString("ascii", offset, offset + 3);
    const json = bytes[0] === 123 && bytes[1] === 34 ? JSON.parse(bytes.toString()) : null;
    if (version !== "3.8") version = bytes.toString("ascii", 9, 12);
    if (json) version = json.skeleton.spine.split(".").slice(0, 2).join(".");
    let spine;
    if (version === "4.2") {
        spine = await import(pathToFileURL(local.resolve("@esotericsoftware/spine-core")));
    } else if (["3.8", "4.0", "4.1"].includes(version)) {
        spine = local("@pixi-spine/runtime-" + version);
    } else {
        throw Error("Unsupported Spine version " + version);
    }
    const loader = new spine.AtlasAttachmentLoader({findRegion: () => ({})});
    const data = json ? new spine.SkeletonJson(loader).readSkeletonData(json)
        : new spine.SkeletonBinary(loader).readSkeletonData(new Uint8Array(bytes));
    if (!data.version.startsWith(version + ".")) throw Error("Version mismatch");
    const clips = {};
    for (const a of data.animations) {
        const hits = a.timelines.flatMap(t => t.events || [])
            .filter(e => e.data.name === "OnAttack").map(e => e.time);
        if (![...hits, a.duration].every(t => Number.isFinite(t) && t >= 0 && t <= a.duration))
            throw Error("Invalid timeline " + a.name);
        clips[a.name] = {
            on_attack: hits.map(t => Math.round(t * 30)),
            duration: Math.round(a.duration * 30),
            event_seconds: hits, duration_seconds: a.duration
        };
    }
    return {version: data.version, clips};
}

console.warn = console.error;
(async () => {
    for await (const line of readline.createInterface({input: process.stdin})) {
        try {
            console.log(JSON.stringify(await timing(Buffer.from(line, "base64"))));
        } catch (e) {
            console.log(JSON.stringify({error: e.message}));
        }
    }
})();
