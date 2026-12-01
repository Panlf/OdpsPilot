export namespace main {
	
	export class Bootstrap {
	    connections: model.Connection[];
	    activeConnId: string;
	    settings: model.Settings;
	    folders: string[];
	    sqlFiles: model.SQLFile[];
	    favorites: string[];
	    app: model.AppInfo;
	
	    static createFrom(source: any = {}) {
	        return new Bootstrap(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connections = this.convertValues(source["connections"], model.Connection);
	        this.activeConnId = source["activeConnId"];
	        this.settings = this.convertValues(source["settings"], model.Settings);
	        this.folders = source["folders"];
	        this.sqlFiles = this.convertValues(source["sqlFiles"], model.SQLFile);
	        this.favorites = source["favorites"];
	        this.app = this.convertValues(source["app"], model.AppInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DataDirInfo {
	    current: string;
	    default: string;
	    custom: boolean;
	    configFile: string;
	    cacheDir: string;
	    logDir: string;
	    writable: boolean;
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DataDirInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.default = source["default"];
	        this.custom = source["custom"];
	        this.configFile = source["configFile"];
	        this.cacheDir = source["cacheDir"];
	        this.logDir = source["logDir"];
	        this.writable = source["writable"];
	        this.exists = source["exists"];
	    }
	}
	export class ImportConnectionsResult {
	    imported: number;
	    failed: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportConnectionsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = source["imported"];
	        this.failed = source["failed"];
	    }
	}

}

export namespace meta {
	
	export class Info {
	    connId: string;
	    tables: number;
	    fetchedAt: string;
	    ageSeconds: number;
	    fileBytes: number;
	    detailCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.tables = source["tables"];
	        this.fetchedAt = source["fetchedAt"];
	        this.ageSeconds = source["ageSeconds"];
	        this.fileBytes = source["fileBytes"];
	        this.detailCount = source["detailCount"];
	    }
	}

}

export namespace model {
	
	export class AppInfo {
	    version: string;
	    goVersion: string;
	    dataDir: string;
	    platform: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.goVersion = source["goVersion"];
	        this.dataDir = source["dataDir"];
	        this.platform = source["platform"];
	    }
	}
	export class Column {
	    name: string;
	    type: string;
	    label?: string;
	
	    static createFrom(source: any = {}) {
	        return new Column(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.label = source["label"];
	    }
	}
	export class ColumnInfo {
	    name: string;
	    type: string;
	    comment: string;
	    notNull: boolean;
	    isPart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ColumnInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.comment = source["comment"];
	        this.notNull = source["notNull"];
	        this.isPart = source["isPart"];
	    }
	}
	export class Connection {
	    id: string;
	    name: string;
	    project: string;
	    endpoint: string;
	    tunnelHost?: string;
	    accessId: string;
	    accessIdMask: string;
	    hasKey: boolean;
	    desc: string;
	    mock: boolean;
	    status: string;
	    lastTestedAt: string;
	    lastError: string;
	
	    static createFrom(source: any = {}) {
	        return new Connection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.project = source["project"];
	        this.endpoint = source["endpoint"];
	        this.tunnelHost = source["tunnelHost"];
	        this.accessId = source["accessId"];
	        this.accessIdMask = source["accessIdMask"];
	        this.hasKey = source["hasKey"];
	        this.desc = source["desc"];
	        this.mock = source["mock"];
	        this.status = source["status"];
	        this.lastTestedAt = source["lastTestedAt"];
	        this.lastError = source["lastError"];
	    }
	}
	export class ConnectionInput {
	    id: string;
	    name: string;
	    project: string;
	    endpoint: string;
	    tunnelHost: string;
	    accessId: string;
	    accessKey: string;
	    desc: string;
	    mock: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.project = source["project"];
	        this.endpoint = source["endpoint"];
	        this.tunnelHost = source["tunnelHost"];
	        this.accessId = source["accessId"];
	        this.accessKey = source["accessKey"];
	        this.desc = source["desc"];
	        this.mock = source["mock"];
	    }
	}
	export class FunctionInfo {
	    name: string;
	    class: string;
	    resources: string[];
	    created: string;
	
	    static createFrom(source: any = {}) {
	        return new FunctionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.class = source["class"];
	        this.resources = source["resources"];
	        this.created = source["created"];
	    }
	}
	export class HistoryEntry {
	    id: string;
	    runId: string;
	    connId: string;
	    connName: string;
	    instanceId: string;
	    sql: string;
	    summary: string;
	    status: string;
	    startedAt: string;
	    durationMs: number;
	    rowCount: number;
	    error: string;
	    logview: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.runId = source["runId"];
	        this.connId = source["connId"];
	        this.connName = source["connName"];
	        this.instanceId = source["instanceId"];
	        this.sql = source["sql"];
	        this.summary = source["summary"];
	        this.status = source["status"];
	        this.startedAt = source["startedAt"];
	        this.durationMs = source["durationMs"];
	        this.rowCount = source["rowCount"];
	        this.error = source["error"];
	        this.logview = source["logview"];
	    }
	}
	export class ImportOptions {
	    delimiter: string;
	    hasHeader: boolean;
	    encoding: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.delimiter = source["delimiter"];
	        this.hasHeader = source["hasHeader"];
	        this.encoding = source["encoding"];
	    }
	}
	export class ImportPreview {
	    path: string;
	    name: string;
	    size: number;
	    delimiter: string;
	    encoding: string;
	    hasHeader: boolean;
	    header: string[];
	    rows: string[][];
	    scanLines: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.delimiter = source["delimiter"];
	        this.encoding = source["encoding"];
	        this.hasHeader = source["hasHeader"];
	        this.header = source["header"];
	        this.rows = source["rows"];
	        this.scanLines = source["scanLines"];
	    }
	}
	export class ImportRequest {
	    connId: string;
	    table: string;
	    path: string;
	    options: ImportOptions;
	    partition: string;
	    createPartition: boolean;
	    overwrite: boolean;
	    columns: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.table = source["table"];
	        this.path = source["path"];
	        this.options = this.convertValues(source["options"], ImportOptions);
	        this.partition = source["partition"];
	        this.createPartition = source["createPartition"];
	        this.overwrite = source["overwrite"];
	        this.columns = source["columns"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ImportResult {
	    table: string;
	    rows: number;
	    skipped: number;
	    elapsedMs: number;
	    partition: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.rows = source["rows"];
	        this.skipped = source["skipped"];
	        this.elapsedMs = source["elapsedMs"];
	        this.partition = source["partition"];
	        this.message = source["message"];
	    }
	}
	export class InstanceInfo {
	    id: string;
	    connId: string;
	    owner: string;
	    sql: string;
	    status: string;
	    startedAt: string;
	    runningSec: number;
	    progress: number;
	    stage: string;
	
	    static createFrom(source: any = {}) {
	        return new InstanceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.connId = source["connId"];
	        this.owner = source["owner"];
	        this.sql = source["sql"];
	        this.status = source["status"];
	        this.startedAt = source["startedAt"];
	        this.runningSec = source["runningSec"];
	        this.progress = source["progress"];
	        this.stage = source["stage"];
	    }
	}
	export class LogLine {
	    time: string;
	    level: string;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new LogLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.level = source["level"];
	        this.text = source["text"];
	    }
	}
	export class WorkerInfo {
	    id: string;
	    status: string;
	    type: string;
	    startTime: string;
	    endTime: string;
	    durationMs: number;
	    inputOps: string[];
	    inputRecords: number;
	    inputBytes: number;
	    outputOps: string[];
	    outputRecords: number;
	    outputBytes: number;
	    tables: string[];
	    cluster: string;
	
	    static createFrom(source: any = {}) {
	        return new WorkerInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.status = source["status"];
	        this.type = source["type"];
	        this.startTime = source["startTime"];
	        this.endTime = source["endTime"];
	        this.durationMs = source["durationMs"];
	        this.inputOps = source["inputOps"];
	        this.inputRecords = source["inputRecords"];
	        this.inputBytes = source["inputBytes"];
	        this.outputOps = source["outputOps"];
	        this.outputRecords = source["outputRecords"];
	        this.outputBytes = source["outputBytes"];
	        this.tables = source["tables"];
	        this.cluster = source["cluster"];
	    }
	}
	export class StageInfo {
	    id: string;
	    short: string;
	    status: string;
	    totalWorkers: number;
	    runningWorkers: number;
	    inputRecords: number;
	    outputRecords: number;
	    inputBytes: number;
	    outputBytes: number;
	    inputOps: string[];
	    outputOps: string[];
	    inputTables: string[];
	    startTime: string;
	    endTime: string;
	    durationMs: number;
	    percent: number;
	    workers?: WorkerInfo[];
	
	    static createFrom(source: any = {}) {
	        return new StageInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.short = source["short"];
	        this.status = source["status"];
	        this.totalWorkers = source["totalWorkers"];
	        this.runningWorkers = source["runningWorkers"];
	        this.inputRecords = source["inputRecords"];
	        this.outputRecords = source["outputRecords"];
	        this.inputBytes = source["inputBytes"];
	        this.outputBytes = source["outputBytes"];
	        this.inputOps = source["inputOps"];
	        this.outputOps = source["outputOps"];
	        this.inputTables = source["inputTables"];
	        this.startTime = source["startTime"];
	        this.endTime = source["endTime"];
	        this.durationMs = source["durationMs"];
	        this.percent = source["percent"];
	        this.workers = this.convertValues(source["workers"], WorkerInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TaskInfo {
	    name: string;
	    type: string;
	    status: string;
	    startTime: string;
	    endTime: string;
	    durationMs: number;
	
	    static createFrom(source: any = {}) {
	        return new TaskInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.status = source["status"];
	        this.startTime = source["startTime"];
	        this.endTime = source["endTime"];
	        this.durationMs = source["durationMs"];
	    }
	}
	export class InstanceLog {
	    instanceId: string;
	    taskName: string;
	    status: string;
	    owner: string;
	    startTime: string;
	    endTime: string;
	    durationMs: number;
	    logview: string;
	    tasks: TaskInfo[];
	    stages: StageInfo[];
	    summary: string;
	    detail: string;
	    plan: string;
	    lines: LogLine[];
	
	    static createFrom(source: any = {}) {
	        return new InstanceLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.instanceId = source["instanceId"];
	        this.taskName = source["taskName"];
	        this.status = source["status"];
	        this.owner = source["owner"];
	        this.startTime = source["startTime"];
	        this.endTime = source["endTime"];
	        this.durationMs = source["durationMs"];
	        this.logview = source["logview"];
	        this.tasks = this.convertValues(source["tasks"], TaskInfo);
	        this.stages = this.convertValues(source["stages"], StageInfo);
	        this.summary = source["summary"];
	        this.detail = source["detail"];
	        this.plan = source["plan"];
	        this.lines = this.convertValues(source["lines"], LogLine);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class PartitionInfo {
	    spec: string;
	    rows: number;
	    size: number;
	    modified: string;
	
	    static createFrom(source: any = {}) {
	        return new PartitionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.spec = source["spec"];
	        this.rows = source["rows"];
	        this.size = source["size"];
	        this.modified = source["modified"];
	    }
	}
	export class PrecheckIssue {
	    level: string;
	    title: string;
	    hint: string;
	
	    static createFrom(source: any = {}) {
	        return new PrecheckIssue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.title = source["title"];
	        this.hint = source["hint"];
	    }
	}
	export class PrecheckResult {
	    ok: boolean;
	    scannedParts: number;
	    estimatedMb: number;
	    estimatedCost: number;
	    issues: PrecheckIssue[];
	    summary: string;
	
	    static createFrom(source: any = {}) {
	        return new PrecheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.scannedParts = source["scannedParts"];
	        this.estimatedMb = source["estimatedMb"];
	        this.estimatedCost = source["estimatedCost"];
	        this.issues = this.convertValues(source["issues"], PrecheckIssue);
	        this.summary = source["summary"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ResourceInfo {
	    name: string;
	    type: string;
	    size: number;
	    created: string;
	    comment: string;
	
	    static createFrom(source: any = {}) {
	        return new ResourceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.size = source["size"];
	        this.created = source["created"];
	        this.comment = source["comment"];
	    }
	}
	export class ResultPage {
	    columns: Column[];
	    rows: string[][];
	    offset: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new ResultPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.columns = this.convertValues(source["columns"], Column);
	        this.rows = source["rows"];
	        this.offset = source["offset"];
	        this.total = source["total"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ResultSetMeta {
	    index: number;
	    title?: string;
	    columns: Column[];
	    rowCount: number;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ResultSetMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.title = source["title"];
	        this.columns = this.convertValues(source["columns"], Column);
	        this.rowCount = source["rowCount"];
	        this.truncated = source["truncated"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RunState {
	    runId: string;
	    connId: string;
	    connName: string;
	    project: string;
	    instanceId: string;
	    sql: string;
	    status: string;
	    progress: number;
	    stage: string;
	    message: string;
	    startedAt: string;
	    durationMs: number;
	    resultSets: ResultSetMeta[];
	    affectedRows: number;
	    logview: string;
	    error: string;
	    autoLimit: number;
	
	    static createFrom(source: any = {}) {
	        return new RunState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.runId = source["runId"];
	        this.connId = source["connId"];
	        this.connName = source["connName"];
	        this.project = source["project"];
	        this.instanceId = source["instanceId"];
	        this.sql = source["sql"];
	        this.status = source["status"];
	        this.progress = source["progress"];
	        this.stage = source["stage"];
	        this.message = source["message"];
	        this.startedAt = source["startedAt"];
	        this.durationMs = source["durationMs"];
	        this.resultSets = this.convertValues(source["resultSets"], ResultSetMeta);
	        this.affectedRows = source["affectedRows"];
	        this.logview = source["logview"];
	        this.error = source["error"];
	        this.autoLimit = source["autoLimit"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SQLFile {
	    id: string;
	    name: string;
	    folder: string;
	    desc: string;
	    content: string;
	    updatedAt: string;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new SQLFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.folder = source["folder"];
	        this.desc = source["desc"];
	        this.content = source["content"];
	        this.updatedAt = source["updatedAt"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class Settings {
	    theme: string;
	    activeConnId: string;
	    historyKeepDays: number;
	    autoRefreshSec: number;
	    maxDisplayRows: number;
	    confirmDestructive: boolean;
	    metaCacheEnabled: boolean;
	    metaAutoRefreshMin: number;
	    defaultLimit: number;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.activeConnId = source["activeConnId"];
	        this.historyKeepDays = source["historyKeepDays"];
	        this.autoRefreshSec = source["autoRefreshSec"];
	        this.maxDisplayRows = source["maxDisplayRows"];
	        this.confirmDestructive = source["confirmDestructive"];
	        this.metaCacheEnabled = source["metaCacheEnabled"];
	        this.metaAutoRefreshMin = source["metaAutoRefreshMin"];
	        this.defaultLimit = source["defaultLimit"];
	    }
	}
	
	export class TableDetail {
	    name: string;
	    comment: string;
	    owner: string;
	    type: string;
	    lifecycle: number;
	    rows: number;
	    size: number;
	    lastModified: string;
	    partitioned: boolean;
	    columns: ColumnInfo[];
	    partitions: PartitionInfo[];
	    project: string;
	    created: string;
	    lastDdl: string;
	    lastAccess: string;
	    fileNum: number;
	    physicalSize: number;
	    isView: boolean;
	    viewText: string;
	
	    static createFrom(source: any = {}) {
	        return new TableDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.comment = source["comment"];
	        this.owner = source["owner"];
	        this.type = source["type"];
	        this.lifecycle = source["lifecycle"];
	        this.rows = source["rows"];
	        this.size = source["size"];
	        this.lastModified = source["lastModified"];
	        this.partitioned = source["partitioned"];
	        this.columns = this.convertValues(source["columns"], ColumnInfo);
	        this.partitions = this.convertValues(source["partitions"], PartitionInfo);
	        this.project = source["project"];
	        this.created = source["created"];
	        this.lastDdl = source["lastDdl"];
	        this.lastAccess = source["lastAccess"];
	        this.fileNum = source["fileNum"];
	        this.physicalSize = source["physicalSize"];
	        this.isView = source["isView"];
	        this.viewText = source["viewText"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableGrant {
	    principal: string;
	    kind: string;
	    name: string;
	    source: string;
	    privileges: string[];
	
	    static createFrom(source: any = {}) {
	        return new TableGrant(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.principal = source["principal"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.privileges = source["privileges"];
	    }
	}
	export class TableGrants {
	    table: string;
	    grants: TableGrant[];
	    raw: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new TableGrants(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.grants = this.convertValues(source["grants"], TableGrant);
	        this.raw = source["raw"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableInfo {
	    name: string;
	    comment: string;
	    type: string;
	    partitioned: boolean;
	    rows: number;
	    size: number;
	    lastModified: string;
	    schema?: string;
	
	    static createFrom(source: any = {}) {
	        return new TableInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.comment = source["comment"];
	        this.type = source["type"];
	        this.partitioned = source["partitioned"];
	        this.rows = source["rows"];
	        this.size = source["size"];
	        this.lastModified = source["lastModified"];
	        this.schema = source["schema"];
	    }
	}
	export class TableListResult {
	    tables: TableInfo[];
	    total: number;
	    fetchedAt: string;
	    fromCache: boolean;
	    ageSec: number;
	    warning: string;
	
	    static createFrom(source: any = {}) {
	        return new TableListResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tables = this.convertValues(source["tables"], TableInfo);
	        this.total = source["total"];
	        this.fetchedAt = source["fetchedAt"];
	        this.fromCache = source["fromCache"];
	        this.ageSec = source["ageSec"];
	        this.warning = source["warning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

