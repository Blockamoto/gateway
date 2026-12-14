package com.blockamoto.gateway.table.preview;

import android.app.Activity;
import android.app.AlertDialog;
import android.os.storage.StorageManager;
import android.os.storage.StorageVolume;
import android.provider.DocumentsContract;
import org.json.JSONObject;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.util.Base64;
import android.view.Gravity;
import android.view.WindowInsets;
import android.webkit.CookieManager;
import android.webkit.JavascriptInterface;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.CheckBox;
import android.widget.FrameLayout;
import android.widget.TextView;
import android.widget.Toast;

import java.io.*;
import java.net.*;
import java.nio.file.Files;
import java.nio.file.StandardCopyOption;
import java.security.SecureRandom;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;

public final class GatewayActivity extends Activity {
    private static final int SAVE = 17, FOLDER = 18;
    private final AtomicBoolean choosing = new AtomicBoolean();
    private volatile File[] volumes = new File[0];
    private final AtomicBoolean saving = new AtomicBoolean();
    private volatile boolean closing;
    private volatile Process engine;
    private FrameLayout root;
    private WebView web;
    private byte[] pending;

    @Override public void onCreate(Bundle saved) {
        super.onCreate(saved);
        root = new FrameLayout(this);
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            root.setOnApplyWindowInsetsListener((v, insets) -> {
                android.graphics.Insets pads = insets.getInsets(WindowInsets.Type.systemBars()
                    | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(pads.left, pads.top, pads.right, pads.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        setContentView(root);

        if (Build.VERSION.SDK_INT >= 33) {
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT, this::back);
        }
        if (getSharedPreferences("preview", MODE_PRIVATE).getBoolean("entered", false)) {
            launch("");
            return;
        }
        getLayoutInflater().inflate(R.layout.setup, root, true);
        CheckBox peers = findViewById(R.id.peers);
        CheckBox headers = findViewById(R.id.headers);
        peers.setOnCheckedChangeListener((button, enabled) -> {
            headers.setEnabled(enabled);
            headers.setChecked(enabled);
            headers.setAlpha(enabled ? 1f : 0.45f);
        });
        findViewById(R.id.enter).setOnClickListener(v -> {
            v.setEnabled(false);
            launch(!peers.isChecked() ? "offline" : headers.isChecked() ? "sync" : "peers");
        });
    }

    private void launch(String choice) {
        message("Gateway Table\nOpening your local Bitcoin sample…");
        new Thread(() -> startEngine(choice), "gateway-start").start();
    }

    private void message(String text) {
        root.removeAllViews();
        TextView view = new TextView(this);
        view.setText(text);
        view.setGravity(Gravity.CENTER);
        view.setTextSize(18);
        view.setTextColor(Color.WHITE);
        view.setPadding(48, 48, 48, 48);
        root.addView(view);
    }

    private void startEngine(String choice) {
        File home = getFilesDir();
        try {
            File seed = new File(home, "sample.zip");
            try (InputStream stream = getAssets().open("sample.zip")) {
                Files.copy(stream, seed.toPath(), StandardCopyOption.REPLACE_EXISTING);
            }
            // Keep WebView localStorage on the same origin across launches.
            SharedPreferences prefs = getSharedPreferences("preview", MODE_PRIVATE);
            int port = prefs.getInt("port", 0);
            if (port == 0) {
                try (ServerSocket s = new ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))) {
                    port = s.getLocalPort();
                }
                if (!prefs.edit().putInt("port", port).commit()) throw new IOException("Port storage");
            }
            byte[] random = new byte[48];
            new SecureRandom().nextBytes(random);
            String token = Base64.encodeToString(random, Base64.URL_SAFE | Base64.NO_WRAP | Base64.NO_PADDING);
            String address = "127.0.0.1:" + port;
            String origin = "http://" + address;
            File binary = new File(getApplicationInfo().nativeLibraryDir, "libgateway.so");
            ProcessBuilder builder = new ProcessBuilder(binary.getPath(), "-no-open", "-no-tray", "-http", address);
            builder.directory(home);
            volumes = getExternalFilesDirs(null);
            StringBuilder roots = new StringBuilder();
            for (File dir : volumes) {
                if (dir == null || dir.getPath().contains(File.pathSeparator)) continue;
                if (roots.length() > 0) roots.append(File.pathSeparator);
                roots.append(dir.getAbsolutePath());
            }
            builder.environment().put("GATEWAY_INDEX_VOLUMES", roots.toString());
            builder.environment().put("HOME", home.getAbsolutePath());
            builder.environment().put("TMPDIR", getCacheDir().getAbsolutePath());
            builder.environment().put("GATEWAY_MOBILE_SESSION", token);
            builder.environment().put("GATEWAY_MOBILE_SETUP", choice);
            builder.redirectErrorStream(true);
            if (closing) return;
            Process child = builder.start();
            engine = child;
            if (closing) { stopEngine(child); return; }
            String stage = "engine launch";
            String cause = "";
            try (BufferedReader output = new BufferedReader(new InputStreamReader(child.getInputStream()))) {
                String line;
                while ((line = output.readLine()) != null) {
                    if (line.equals("UI: " + origin)) {
                        stage = "opening Table";
                        prefs.edit().putBoolean("entered", true).apply();
                        runOnUiThread(() -> open(origin, token));
                    } else if (line.matches("GatewayStage [a-z]+")) {
                        stage = line.substring("GatewayStage ".length());
                    } else if (line.startsWith("ERROR:") || line.startsWith("CANNOT LINK EXECUTABLE")) {
                        cause = describe(line);
                    } else if (line.startsWith("GatewayDNS ")) {
                        resolve(child, line.substring("GatewayDNS ".length()));
                    }
                }
            }
            int code = child.waitFor();
            String detail = "Preview 6 · " + stage + cause;
            if (!closing) runOnUiThread(() -> message("Gateway stopped (" + code + ").\n" + detail +
                "\n\nPlease share this message. Keep your app data in place."));
        } catch (Exception e) {
            if (!closing) runOnUiThread(() -> message("Gateway could not start.\n" +
                e.getClass().getSimpleName() + " · Close and reopen the app."));
        }
    }

    private static String describe(String error) {
        if (error.startsWith("CANNOT LINK")) return " · Android loader";
        if (error.contains("permission denied")) return " · permission denied";
        if (error.contains("no such file")) return " · missing file";
        if (error.contains("address already in use")) return " · port busy";
        if (error.contains("profile is in use")) return " · profile busy";
        if (error.contains("incomplete Table")) return " · incomplete profile";
        if (error.contains("checksum")) return " · sample mismatch";
        if (error.contains("no space")) return " · storage full";
        if (error.contains("invalid app")) return " · profile location";
        if (error.contains("read-only")) return " · read-only storage";
        return " · startup error";
    }

    // Go only requests Bitcoin seed lookups when peer discovery is enabled.
    private void resolve(Process child, String hostname) {
        if (!hostname.matches("[a-z0-9.-]{1,253}")) return;
        new Thread(() -> {
            StringBuilder result = new StringBuilder(hostname);
            try {
                for (InetAddress ip : InetAddress.getAllByName(hostname)) {
                    result.append(' ').append(ip.getHostAddress());
                }
            } catch (UnknownHostException ignored) { /* Empty answer, engine retries. */ }
            if (closing || !child.isAlive()) return;
            OutputStream input = child.getOutputStream();
            synchronized (input) {
                try {
                    input.write(result.append('\n').toString().getBytes(java.nio.charset.StandardCharsets.US_ASCII));
                    input.flush();
                } catch (IOException ignored) { /* Engine exited. */ }
            }
        }, "gateway-resolve").start();
    }

    private void open(String origin, String token) {
        if (closing || engine == null || !engine.isAlive()) return;
        WebView view = new WebView(this);
        web = view;
        WebSettings settings = view.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setCacheMode(WebSettings.LOAD_NO_CACHE);
        view.setWebChromeClient(new WebChromeClient());
        view.setWebViewClient(new WebViewClient() {
            private boolean local(Uri uri) {
                return "http".equals(uri.getScheme()) && origin.equals("http://" + uri.getEncodedAuthority());
            }
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest req) {
                return !local(req.getUrl());
            }
            @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest req) {
                if (local(req.getUrl())) return null;
                return new WebResourceResponse("text/plain", "UTF-8", 403, "Local only", null,
                    new ByteArrayInputStream(new byte[0]));
            }
        });
        view.addJavascriptInterface(new Export(), "GatewayAndroid");
        CookieManager cookies = CookieManager.getInstance();
        cookies.setAcceptThirdPartyCookies(view, false);
        cookies.setCookie(origin + "/", "GatewayMobile=" + token + "; Path=/; HttpOnly; SameSite=Strict", ok -> {
            if (closing) return;
            if (!ok) { message("Gateway could not open its private session."); return; }
            root.removeAllViews();
            root.addView(view);
            view.loadUrl(origin + "/?resolve=table.gateway");
        });
    }

    // Only offer a user-confirmed document picker. The page cannot supply a path.
    public final class Export {
        @JavascriptInterface public boolean chooseVolume() {
            if (closing || !choosing.compareAndSet(false, true)) return false;
            runOnUiThread(() -> {
                if (closing) return;
                try {
                    startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE), FOLDER);
                } catch (RuntimeException unavailable) {
                    finishFolder("", "Android folder picker unavailable.");
                }
            });
            return true;
        }

        @JavascriptInterface public boolean save(String name, String content) {
            if (closing || name == null || content == null || content.length() > 8388608 ||
                !name.matches("gateway-[a-z0-9_-]{1,100}[.](json|csv)") || !saving.compareAndSet(false, true))
                return false;
            runOnUiThread(() -> {
                if (closing) return;
                pending = content.getBytes(java.nio.charset.StandardCharsets.UTF_8);
                Intent intent = new Intent(Intent.ACTION_CREATE_DOCUMENT);
                intent.addCategory(Intent.CATEGORY_OPENABLE);
                intent.setType(name.endsWith(".csv") ? "text/csv" : "application/json");
                intent.putExtra(Intent.EXTRA_TITLE, name);
                try { startActivityForResult(intent, SAVE); }
                catch (android.content.ActivityNotFoundException e) {
                    pending = null;
                    saving.set(false);
                    toast("No document picker available.");
                }
            });
            return true;
        }
    }

    private void toast(String text) { Toast.makeText(this, text, Toast.LENGTH_LONG).show(); }

    // Document providers do not supply the filesystem operations required
    // by the index. Use the tree only to identify a mounted storage volume.
    private void finishFolder(String path, String error) {
        choosing.set(false);
        if (closing || web == null) return;
        String script = "window.dispatchEvent(new CustomEvent('gateway-folder',{detail:{path:"
            + JSONObject.quote(path) + ",error:" + JSONObject.quote(error) + "}}))";
        web.evaluateJavascript(script, null);
    }

    private void confirmVolume(Uri tree) {
        if (tree == null) { finishFolder("", ""); return; }
        try {
            if ("com.android.externalstorage.documents".equals(tree.getAuthority())
                    && "content".equals(tree.getScheme()) && DocumentsContract.isTreeUri(tree)) {
                String id = DocumentsContract.getTreeDocumentId(tree).split(":", 2)[0];
                StorageManager storage = getSystemService(StorageManager.class);
                for (File dir : volumes) {
                    if (dir == null || !dir.isDirectory() || !dir.canWrite()) continue;
                    StorageVolume drive = storage.getStorageVolume(dir);
                    if (drive == null || !(drive.isPrimary() ? "primary".equalsIgnoreCase(id)
                            : id.equalsIgnoreCase(drive.getUuid()))) continue;
                    File target = drive.isPrimary() ? new File(getFilesDir(), "blocks-on-demand-data") : dir;
                    String path = target.getAbsolutePath();
                    new AlertDialog.Builder(this).setTitle("Use " + drive.getDescription(this) + "?")
                        .setMessage("Gateway will keep indexes in its app folder on this drive. The selected folder stays untouched. Uninstalling removes app data.\n\n"
                            + path + "\n" + android.text.format.Formatter.formatFileSize(this, target.getUsableSpace()) + " available")
                        .setPositiveButton("Use drive", (d, w) -> finishFolder(path, ""))
                        .setNegativeButton("Cancel", (d, w) -> finishFolder("", ""))
                        .setOnCancelListener(d -> finishFolder("", "")).show();
                    return;
                }
            }
        } catch (RuntimeException unavailable) {
            // A removable volume may disappear while the picker is open.
        }
        finishFolder("", "Choose a local folder on this phone or a mounted SD card. Reopen Gateway if you just inserted the card.");
    }

    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == FOLDER) {
            confirmVolume(result == RESULT_OK && data != null ? data.getData() : null);
            return;
        }
        if (request != SAVE) return;
        byte[] bytes = pending;
        pending = null;
        Uri uri = data == null ? null : data.getData();
        if (result != RESULT_OK || bytes == null || uri == null || !"content".equals(uri.getScheme())) {
            saving.set(false);
            if (result == RESULT_OK) toast("Export interrupted. Please preview the range again.");
            return;
        }
        new Thread(() -> {
            try {
                try (OutputStream stream = getContentResolver().openOutputStream(uri, "wt")) {
                    if (stream == null) throw new IOException();
                    stream.write(bytes);
                }
                runOnUiThread(() -> toast("Export saved."));
            } catch (Exception e) {
                runOnUiThread(() -> toast("Could not save the export."));
            } finally { saving.set(false); }
        }, "gateway-save").start();
    }

    private void back() {
        if (web != null && web.canGoBack()) web.goBack();
        else finish();
    }
    @Override public void onBackPressed() { back(); }

    private static void stopEngine(Process process) {
        try {
            process.getOutputStream().close();
            if (!process.waitFor(5, TimeUnit.SECONDS)) process.destroy();
        } catch (Exception e) { process.destroy(); }
    }

    @Override protected void onDestroy() {
        closing = true;
        Process child = engine;
        if (child != null) new Thread(() -> stopEngine(child), "gateway-stop").start();
        if (web != null) {
            root.removeAllViews();
            web.destroy();
        }
        super.onDestroy();
    }
}
