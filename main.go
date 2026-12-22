package main

import (
	"./internal/cleanup"
	"./internal/datadir"
	"./internal/updateapply"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type app struct {
	indexSpace             indexBudget
	rawRange               rawRangeController
	fieldRun               fieldRunController
	mobileDNS              *mobileResolver
	shippedHashes          []byte // immutable before workers start
	tableBlockCache        tableBlockCache
	sheetBlocks            sheetBlocksCache
	tableHeaders           tableHeaderPrefix
	closeRecipeWorkbench   func()
	updater                *desktopUpdater
	updateAPIWork          sync.WaitGroup
	updateBackgroundWork   sync.WaitGroup
	indexMu                sync.Mutex
	indexRunMu             sync.Mutex
	indexStatusPoll        indexStatusPollCache
	indexRunLoaded         bool
	indexRunState          indexRunDocument
	indexRunError          error
	indexRunActiveID       string                  // guarded by indexMu
	indexRunSourceBlock    indexRunSourceFunc      // optional injected source; fixed before a run starts
	parcelEvidenceHooks079 *parcelEvidenceHooks079 // optional injected fixture; fixed before a run starts
	indexLiveMu            sync.Mutex
	indexLiveControlMu     sync.Mutex // policy changes, pause and supervisor decisions
	indexLiveLast          string
	indexLiveRuntime       map[string]indexLiveRuntime
	timelineMu             sync.Mutex
	timelineSourceHeights  map[string]timelineHeaderHint

	indexJob           indexJob
	indexCancel        func()
	indexQueueLoaded   bool
	indexQueueError    error
	indexQueue         []indexQueueEntry
	servingMu          sync.Mutex
	servingReadiness   bitcoinServingReadiness
	servingRefreshing  bool
	servingChecked     time.Time
	setupMu            sync.Mutex
	coreScanStop       bool // protected by coreStoreMu
	headerChainMu      sync.RWMutex
	headerControlMu    sync.Mutex
	headerCancel       func()
	headerWake         chan struct{}
	headerNeededHeight int64

	network *bitcoinNetwork

	asyncIndex        bool
	ingest            chan blockView
	dataDir           string
	headersPath       string
	preferred         []string
	gatewayListen     string
	mu                sync.RWMutex
	status            appStatus
	fetchMu           sync.Mutex
	objectsMu         sync.Mutex
	objects           map[string]*objectFetch
	blockBaseAcquire  func(context.Context, blockTarget, appSettings) (blockView, error) // explicit test/source injection
	knowledgeMu       sync.Mutex
	knowledgeClosing  bool
	knowledgeSeen     map[string]bool
	cacheSaveMu       sync.Mutex
	cacheWritePending bool
	activationMu      sync.Mutex
	activations       map[string]*activationRequest
	contentURL        string
	migrationMu       sync.Mutex
	migrationCancel   func()
	migration         migrationJob
	ordMu             sync.Mutex
	ordViewerMu       sync.Mutex
	ordViewers        map[string]*ordViewerSession
	headerSyncMu      sync.Mutex

	settingsMu      sync.RWMutex
	settings        appSettings
	source          *overlayServer
	peerMu          sync.RWMutex
	overlayPeers    []overlayPeer
	peerScanAt      time.Time
	peerDiscovering bool

	cacheMu    sync.RWMutex
	cacheIndex cacheIndex

	coreStoreMu sync.RWMutex
	coreStore   coreBlockStore

	coverageMu sync.RWMutex
	coverage   coverageState

	graphStoreMu sync.RWMutex
	graphBuildMu sync.RWMutex
	graphBuild   graphBuildState
	graphCancel  func()

	satlineMu           sync.Mutex
	satlineInitErr      string
	satlineWorkMu       sync.Mutex
	satlineJobsMu       sync.Mutex
	satlineJobs         map[string]*satlineJob
	satlineActiveJob    string
	satlineNetMu        sync.Mutex
	satlineNetStats     satlineNetworkStats
	satlineRates        map[string]satlineRateBucket
	satlineNetworkSlots chan struct{}

	syncMu     sync.RWMutex
	syncJob    syncJobState
	syncCancel func()

	skinDir          string
	skinName         string
	runtimeURL       string
	browserNamespace string
	domainBridge     *domainBridge
	browserCompanion browserCompanionState
}

func main() {
	if import079Entry == "wizard" && (len(os.Args) == 1 || len(os.Args) == 2 && os.Args[1] == "-no-open") {
		fatalIf(runTableImport(append([]string{"wizard"}, os.Args[1:]...), os.Stdout))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "table-import" {
		fatalIf(runTableImport(os.Args[2:], os.Stdout))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "migrate-079" {
		fatalIf(fmt.Errorf("the earlier migration command is retired. To review a stopped profile use table-import wizard. Existing migration folders must remain separate"))
		return
	}
	verifyBootstrap := flag.Bool("verify-release-bootstrap", false, "check the packaged hash snapshot and update provisioning without opening a profile")
	verifyHashSource := flag.String("verify-hash-source", "", "validate release hash records against this genesis-first mainnet header source")
	dataFlag := flag.String("data", "", "Gateway data directory (optional custom profile)")
	peerFlag := flag.String("peer", "", "optional Bitcoin peer host:port to try first")
	gatewayPeerFlag := flag.String("gateway-peer", "", "optional manual Gateway peer host:port")
	legacyBODPeerFlag := flag.String("bod-peer", "", "deprecated alias for -gateway-peer")
	gatewayListenFlag := flag.String("gateway-listen", "", "optional Gateway TCP listen address; custom addresses disable LAN UDP discovery")
	setupFlag := flag.Bool("setup", false, "open the resumable guided setup")
	noOpen := flag.Bool("no-open", false, "do not open the browser automatically")
	background := flag.Bool("background", false, "run silently in the background without opening the main window")
	handleURI := flag.String("handle-uri", "", "handle a god:// URI or .bitcoin target (used by Gateway On Demand integration)")
	installUser := flag.Bool("install-user", false, "register per-user Windows startup and Gateway On Demand god:// integration")
	uninstallUser := flag.Bool("uninstall-user", false, "remove per-user Windows startup and Gateway On Demand integration")
	enableBitcoinDomain := flag.Bool("enable-bitcoin-domain", false, "install the Windows .bitcoin NRPT rule (administrator approval required)")
	disableBitcoinDomain := flag.Bool("disable-bitcoin-domain", false, "remove the Windows .bitcoin NRPT rule (administrator approval required)")
	domainBridgeFlag := flag.Bool("local-domain-bridge", false, "start local DNS/HTTP namespace bridge for this run without changing operating-system DNS")
	noTray := flag.Bool("no-tray", false, "disable the Windows system tray helper")
	httpAddr := flag.String("http", "127.0.0.1:0", "local HTTP/API listen address")
	skinFlag := flag.String("skin", "", "optional custom skin directory or index.html")
	flag.Usage = cliHelp
	flag.Parse()
	if *verifyBootstrap || *verifyHashSource != "" {
		fatalIf(verifyReleaseBootstrap(*verifyHashSource))
		return
	}

	// System-integration maintenance commands are intentionally handled before
	// any Bitcoin/network startup. The portable build never calls these unless
	// the user explicitly asks it to.
	if *installUser {
		exe, err := os.Executable()
		fatalIf(err)
		fatalIf(userInstall(exe, true, true))
		fmt.Println("Registered Windows startup and Gateway On Demand god:// for the current user.")
		return
	}
	if *uninstallUser {
		userUninstallIntegration()
		fmt.Println("Removed per-user Gateway Client startup and Gateway On Demand integration.")
		return
	}
	if *enableBitcoinDomain {
		fatalIf(setBitcoinDomainRuleElevated(true))
		fmt.Println("Installed the .bitcoin namespace rule. Gateway Client must be running for resolution.")
		return
	}
	if *disableBitcoinDomain {
		fatalIf(setBitcoinDomainRuleElevated(false))
		fmt.Println("Removed the .bitcoin namespace rule.")
		return
	}

	mobileStage("profile")
	dataDir, err := chooseDataDir(*dataFlag)
	var migrationRecovery *datadir.RecoveryRequired
	if errors.As(err, &migrationRecovery) {
		request := migrationRecovery.Request
		if !request.Busy {
			cmd := exec.Command(request.HelperPath, "-recover", "-plan", request.PlanPath, "-plan-sha256", request.PlanSHA256)
			cmd.Dir = filepath.Dir(request.HelperPath)
			hideUpdateHelper(cmd)
			fatalIf(cmd.Start())
		}
		fmt.Println("Gateway is completing an update. Reopen it afterward to move your data to the Gateway folder.")
		return
	}
	fatalIf(err)
	fatalIf(os.MkdirAll(dataDir, 0755))
	// Direct desktop launches use the same authenticated interruption recovery
	// as the launcher. The helper's own child must reach its startup handshake.
	if tableMobileBuild == "" && os.Getenv("GATEWAY_UPDATE_ACK_PATH") == "" {
		exe, exeErr := os.Executable()
		fatalIf(exeErr)
		recovery, recoveryErr := updateapply.PendingRecovery(filepath.Dir(exe), dataDir)
		fatalIf(recoveryErr)
		if recovery != nil {
			if !recovery.Busy {
				cmd := exec.Command(recovery.HelperPath, "-recover", "-plan", recovery.PlanPath, "-plan-sha256", recovery.PlanSHA256)
				cmd.Dir = filepath.Dir(recovery.HelperPath)
				hideUpdateHelper(cmd)
				fatalIf(cmd.Start())
			}
			fmt.Println("Gateway is recovering or completing an update. Your profile has been retained.")
			return
		}
	}
	cliArgs := flag.Args()
	if handled, code := runEarlyIndexCLI(dataDir, cliArgs); handled {
		os.Exit(code)
	}
	cliOnly := len(cliArgs) > 0 && !strings.EqualFold(cliArgs[0], "ui") && !strings.EqualFold(cliArgs[0], "serve-ui")
	if !cliOnly && *setupFlag {
		if running, e := readRuntimeInfo(dataDir); e == nil && runtimeAlive(running) {
			fatalIf(openBrowser(running.URL + "/?setup=1"))
			return
		}
	}
	if !cliOnly && tableMobileBuild == "" {
		target := strings.TrimSpace(*handleURI)
		openExisting := !*background && target == ""
		if forwardToRunningInstance(dataDir, target, openExisting) {
			return
		}
	}
	mobileStage("lock")
	profileLock, lockErr := cleanup.Acquire(dataDir)
	fatalIf(lockErr)
	defer profileLock.Close()
	if e := cleanup.Mark(dataDir, "profile"); e != nil {
		fmt.Fprintln(os.Stderr, "Profile ownership warning:", e)
	}
	if runtime.GOOS == "windows" {
		exe, _ := os.Executable()
		if _, e := os.Stat(filepath.Join(filepath.Dir(exe), "installed.marker")); e == nil {
			if e := cleanup.Register(os.Getenv("LOCALAPPDATA"), dataDir, "profile"); e != nil {
				fmt.Fprintln(os.Stderr, "Profile registration warning:", e)
			}
		}
	}
	mobileStage("storage")
	fatalIf(migrateV02Data(dataDir))
	fatalIf(writeCompatibilityMeta(dataDir))

	preferred := []string{}
	if *peerFlag != "" {
		preferred = append(preferred, normalizePeer(*peerFlag))
	}

	a := &app{asyncIndex: true,
		dataDir:     dataDir,
		headersPath: filepath.Join(dataDir, "headers", "headers.bin"),
		preferred:   preferred,
		status:      appStatus{Message: "Preparing Bitcoin header cache…"},
	}
	// Android ships the verified sample in assets, with no adjacent desktop
	// bootstrap files or executable-based update recovery.
	if tableMobileBuild == "" {
		exePath, err := os.Executable()
		fatalIf(err)
		hashes, snapshot, err := readShippedHashes(filepath.Dir(exePath))
		if err != nil {
			a.status.HashSnapshotError = err.Error()
		}
		a.shippedHashes = hashes
		a.status.HashSnapshotCount = int64(len(hashes) / 32)
		if len(hashes) > 0 {
			a.status.HashSnapshotTipHash = snapshot.TipHash
		}
	}
	a.status.HashSnapshotHeight = a.shippedHashHeight()
	mobileStage("settings")
	a.settings, err = a.loadSettings()
	fatalIf(err)
	if tableMobileBuild != "" {
		mobileStage("setup")
		fatalIf(a.prepareMobile(os.Getenv("GATEWAY_MOBILE_SETUP"), os.Getenv("GATEWAY_MOBILE_SESSION")))
	}
	a.initCoreBlockStore()
	a.cacheIndex = newCacheIndex()
	a.loadCacheIndex()
	a.loadCoverage()
	a.loadMigration()
	a.loadSyncState()
	manualGateway := strings.TrimSpace(*gatewayPeerFlag)
	if manualGateway == "" {
		manualGateway = strings.TrimSpace(*legacyBODPeerFlag)
	}
	if manualGateway != "" {
		a.settings.ManualPeer = manualGateway
	}
	if dir, name, err := resolveSkinPath(*skinFlag); err != nil {
		fatalIf(err)
	} else {
		a.skinDir, a.skinName = dir, name
	}
	// Reserve the browser origin before any network workers start. The data
	// directory is already locked, so only this process can assign its port.
	var ln net.Listener
	if !cliOnly {
		explicit := tableMobileBuild != ""
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "http" {
				explicit = true
			}
		})
		ln, a.browserNamespace, err = listenProfileHTTP(dataDir, *httpAddr, explicit)
		if err != nil && !explicit && !*noOpen && !*background {
			showProfileOriginError(err)
		}
		fatalIf(err)
	}
	a.gatewayListen = strings.TrimSpace(*gatewayListenFlag)
	a.source = newOverlayServer(a)
	if !cliOnly {
		if err := a.startBitcoinListener(); err != nil {
			fmt.Println("P2P share warning:", err)
		}
	}

	// Prime persisted header status synchronously so CLI/API queries can run
	// immediately. Header synchronization is never a retrieval gate.
	a.primeHeaderStatus()
	a.headerWake = make(chan struct{}, 1)
	a.network = newBitcoinNetwork(a)
	a.network.start()
	a.startUpdateAwareWorker(a.coreStoreMaintenanceLoop)
	a.startUpdateAwareWorker(a.superviseIndependentHeaders)
	a.refreshPeersAsync()

	if handled, code := runCLI(a, cliArgs); handled {
		os.Exit(code)
	}
	a.startUpdateAwareWorker(func() {
		// The profile lock excludes other processes. Builders also enter the
		// migration lock before opening Blocks; readers retain the old snapshot
		// until the complete verified replacement root is published.
		if err := migrateBlockBodiesContext(a.network.ctx, a.dataDir); err != nil {
			fmt.Fprintln(os.Stderr, "Blocks body migration deferred (legacy data retained):", err)
		}
		a.superviseLiveIndexes(a.network.ctx)
	})

	mobileStage("listener")
	if ln == nil {
		ln, err = net.Listen("tcp", *httpAddr)
		fatalIf(err)
	}
	url := "http://" + ln.Addr().String()

	mux := http.NewServeMux()
	mux.HandleFunc("/", a.handleHome)
	// Both namespaces are public. The original skin uses /api and newer clients use /api/v1.
	registerAlias := func(path string, handler http.HandlerFunc) {
		mux.HandleFunc("/api/"+path, handler)
		mux.HandleFunc("/api/v1/"+path, handler)
	}
	registerAlias("status", a.handleStatus)
	registerAlias("hashes", a.handleShippedHashes)
	registerAlias("meta", a.handleMeta)
	registerAlias("modules", a.handleModules)
	registerAlias("fetch", a.handleFetch)
	registerAlias("search", a.handleSearch)
	registerAlias("p2p/status", a.handleP2PStatus)
	registerAlias("settings", a.handleSettings)
	registerAlias("tx/resolve", a.handleResolveTx)
	registerAlias("prevout/resolve", a.handleResolvePrevout)
	registerAlias("sync/status", a.handleSyncStatus)
	registerAlias("sync/start", a.handleSyncStart)
	registerAlias("sync/stop", a.handleSyncStop)
	registerAlias("coverage", a.handleCoverage)
	registerAlias("resolve", a.handleLocalResolve)
	registerAlias("runtime/ping", a.handleRuntimePing)
	registerAlias("runtime/quit", a.handleRuntimeQuit)
	registerAlias("runtime/toggle-serving", a.handleRuntimeToggleServing)
	registerAlias("system/status", a.handleSystemStatus)
	registerAlias("system/startup", a.handleSystemStartup)
	registerAlias("system/god", a.handleSystemGOD)
	registerAlias("system/ond", a.handleSystemOND)
	registerAlias("system/bitcoin-domain", a.handleSystemBitcoinDomain)

	a.registerGatewayRoutes(mux)
	a.registerIndexRoutes(mux)
	a.closeRecipeWorkbench = a.registerBRecipeRoutes(mux)
	defer a.closeRecipeWorkbench()
	executable, exeErr := os.Executable()
	if exeErr == nil && portablePreviewBuild == "" {
		restartArgs, restartErr := desktopUpdateRestartArgs(os.Args[1:], dataDir, url)
		if restartErr != nil {
			restartArgs = os.Args[1:]
		}
		a.updater = newDesktopUpdater(dataDir, executable, appVersion, restartArgs, func() bool { a.settingsMu.RLock(); defer a.settingsMu.RUnlock(); return !a.settings.NetworkDisabled }, a.shutdownForUpdate)
		a.updater.headerCheck = a.syncHeaderUpdates
		if restartErr != nil {
			a.updater.restartError = restartErr.Error()
		}
	}
	a.registerUpdateRoutes(mux)

	a.runtimeURL = url
	mobileStage("runtime")
	fatalIf(writeRuntimeInfo(dataDir, url))
	if *domainBridgeFlag || (runtime.GOOS == "windows" && nrptRulePresent()) {
		a.startDomainBridge()
	}
	if runtime.GOOS == "windows" && !*noTray {
		a.startWindowsTray(url)
	}

	fmt.Println("Gateway Client v" + appVersion)
	fmt.Println("Gateway Client: explore Bitcoin blocks and fetch only the data you request.")
	fmt.Println("UI:", url)
	fmt.Println("Data:", dataDir)
	fmt.Println("Bitcoin P2P supplies headers and requested blocks. Gateway peerhood is locked in this testing build.")
	fmt.Println("Compatibility: app >=", minCompatibleAppVersion, "· storage schema", storageSchemaVersion, "· headers reusable")
	fmt.Printf("Local API: v%d · skin API v%d · skin %s\n", localAPIVersion, skinAPIVersion, a.activeSkinName())
	fmt.Println()

	a.restoreRawRange()
	a.restoreFieldRun()
	a.resumeSyncIfNeeded()
	go func() {
		time.Sleep(350 * time.Millisecond)
		if target := strings.TrimSpace(*handleURI); target != "" {
			if req, e := a.createActivation(target); e == nil {
				_ = openBrowser(url + "/?activation=" + req.ID)
			} else {
				_ = openBrowser(browserResolveURL(url, target))
			}
			return
		}
		if !*noOpen && !*background {
			if *setupFlag {
				_ = openBrowser(url + "/?setup=1")
			} else {
				_ = openBrowser(url)
			}
		}
	}()

	server := &http.Server{Handler: a.guardGateway(a.guardSatlineAPI(mux)), ReadHeaderTimeout: 5 * time.Second}
	if tableMobileBuild != "" {
		mobileStage("session")
		fatalIf(a.attachMobile(server))
	}
	go a.acknowledgeUpdateStartup()
	if a.updater != nil {
		go a.updater.supervise(a.network.ctx)
	}
	fatalIf(server.Serve(ln))
}

func (a *app) setStatus(fn func(*appStatus)) {
	a.mu.Lock()
	priorHeight, priorHash := a.status.HeaderHeight, a.status.TipHash
	fn(&a.status)
	changed := priorHeight != a.status.HeaderHeight || priorHash != a.status.TipHash
	a.mu.Unlock()
	if changed {
		notifyParcelAuthorityChange079(a.dataDir)
	}
}
func (a *app) getStatus() appStatus { a.mu.RLock(); defer a.mu.RUnlock(); return a.status }

// primeHeaderStatus exposes the already-persisted header coverage immediately.
// It does no network I/O. This is what lets both the CLI and the UI answer
// queries while a full header refresh continues independently.
func (a *app) primeHeaderStatus() {
	if a.hasHashPackage() {
		if _, err := os.Stat(a.headersPath); os.IsNotExist(err) {
			a.setStatus(func(s *appStatus) {
				s.HeaderHeight, s.HeaderCount, s.TipHash = -1, 0, ""
				s.Ready = len(a.shippedHashes) > 0
				s.Message = "Shipped Bitcoin hashes ready. Header synchronization is optional."
				if !s.Ready {
					s.Message = s.HashSnapshotError
				}
			})
			return
		}
	}
	count, err := ensureHeaderFile(a.headersPath)
	if err != nil {
		a.setStatus(func(s *appStatus) {
			s.HeaderCount, s.HeaderHeight = 0, -1
			s.Ready, s.Syncing = false, false
			s.Error, s.Message = err.Error(), "Header cache error"
		})
		return
	}
	tip := ""
	if count > 0 {
		if h, e := a.readSelectedHeader(count - 1); e == nil {
			x := hash256(h)
			tip = reverseHex(x[:])
		}
	}
	a.setStatus(func(s *appStatus) {
		s.HeaderCount, s.HeaderHeight, s.TipHash = count, count-1, tip
		s.Ready = count > 0
		s.Message = "Cached headers ready; background verification sync has not started yet."
	})
}

func (a *app) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.getStatus())
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
func chooseDataDir(s string) (string, error) {
	if tableMobileBuild != "" {
		if s != "" || tableSeedSHA256 == "" {
			return "", fmt.Errorf("invalid app profile configuration")
		}
		return tableDesktopProfile("")
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if tableSeedSHA256 != "" && s == "" {
		return tableDesktopProfile(filepath.Dir(exe))
	}
	return datadir.ResolveSelected(filepath.Dir(exe), os.Getenv("LOCALAPPDATA"), runtime.GOOS, s, os.Getenv("GATEWAY_UPDATE_ACK_PATH") != "")
}
func fatalIf(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}
