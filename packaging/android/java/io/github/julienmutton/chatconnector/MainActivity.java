package io.github.julienmutton.chatconnector;

import android.Manifest;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Intent;
import android.content.pm.ApplicationInfo;
import android.content.res.Configuration;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.PowerManager;
import android.provider.Settings;
import android.util.Log;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.webkit.JavascriptInterface;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.ProgressBar;
import android.widget.Toast;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;

/** Shows the same window as the desktop app. */
public class MainActivity extends Activity {
    private WebView window;
    private ProgressBar loading;
    private volatile boolean atTailscale;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        requestWindowFeature(Window.FEATURE_NO_TITLE);
        boolean dark = (getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES;
        window = new WebView(this);
        window.getSettings().setJavaScriptEnabled(true);
        window.getSettings().setDomStorageEnabled(true); // remembers “Not now”
        window.getSettings().setJavaScriptCanOpenWindowsAutomatically(true); // to open the passkey page in the browser
        window.addJavascriptInterface(new App(), "androidApp");
        WebView.setWebContentsDebuggingEnabled((getApplicationInfo().flags & ApplicationInfo.FLAG_DEBUGGABLE) != 0); // for test.sh
        window.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if ("127.0.0.1".equals(request.getUrl().getHost())) return false;
                Intent page = new Intent(Intent.ACTION_VIEW, request.getUrl());
                atTailscale = "login.tailscale.com".equals(request.getUrl().getHost());
                if (atTailscale || "dashboard.ngrok.com".equals(request.getUrl().getHost())) {
                    // Asks the browser for a page on top of this app (a custom tab). Google refuses sign-ins inside a web view.
                    Bundle tab = new Bundle();
                    tab.putBinder("android.support.customtabs.extra.SESSION", null);
                    page.putExtras(tab);
                }
                try {
                    startActivity(page);
                } catch (ActivityNotFoundException e) {
                    Toast.makeText(MainActivity.this, "No browser is installed", Toast.LENGTH_LONG).show();
                }
                return true;
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                // Android's web view refuses the page's own copy function.
                view.evaluateJavascript("navigator.clipboard.writeText = async text => androidApp.copy(text);" + colors(dark), null);
                loading.setVisibility(View.GONE);
            }

            /** Android ends the page's process when memory is short. Unhandled, that would close the window. */
            @Override
            public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
                Log.e("ChatConnector", "page ended, crashed: " + detail.didCrash());
                if (detail.didCrash()) finish(); // opening it again could crash again without end
                else recreate();
                return true;
            }
        });
        int background = color(dark ? "system_neutral1_900" : "system_neutral1_50", dark ? 0xff131316 : 0xfff4f4f6);
        window.setBackgroundColor(background);
        getWindow().setStatusBarColor(background);
        getWindow().setNavigationBarColor(color(dark ? "system_neutral2_800" : "system_neutral2_100", dark ? 0xff1a1a1e : 0xffeaeaee));
        if (!dark) getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR);
        loading = new ProgressBar(this);
        FrameLayout screen = new FrameLayout(this);
        screen.setBackgroundColor(background);
        screen.addView(window);
        screen.addView(loading, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.CENTER));
        setContentView(screen);
        open(getIntent());
    }

    @Override
    protected void onNewIntent(Intent intent) {
        if (!intent.hasExtra("back")) open(intent);
    }

    @Override
    protected void onResume() {
        super.onResume();
        atTailscale = false;
    }

    /** Starts the server if needed and shows its window. */
    private void open(Intent intent) {
        startForegroundService(new Intent(this, ServerService.class));
        boolean password = intent.getData() != null; // the "Forgot password?" link
        if (window.getUrl() != null && !password) {
            window.reload();
            return;
        }
        new Thread(() -> {
            try {
                for (int i = 0; i < 60; i++) {
                    Process link = ServerService.program(this, ServerService.path(this), "--link").start();
                    String url = new BufferedReader(new InputStreamReader(link.getInputStream())).readLine();
                    if (link.waitFor() == 0 && url != null) {
                        runOnUiThread(() -> window.loadUrl(password ? url + "#password" : url));
                        return;
                    }
                    Thread.sleep(500);
                }
                runOnUiThread(() -> Toast.makeText(this, "The server did not start. Close the app and open it again.", Toast.LENGTH_LONG).show());
            } catch (IOException | InterruptedException e) {
                Log.e("ChatConnector", "window not opened", e);
            }
        }).start();
    }

    @Override
    public void onBackPressed() {
        window.evaluateJavascript("window.goBack ? goBack() : history.length > 1 && (history.back(), true)", handled -> {
            if (!"true".equals(handled)) moveTaskToBack(true);
        });
    }

    /** The answer about notifications. The question about the battery comes after it. */
    @Override
    public void onRequestPermissionsResult(int request, String[] permissions, int[] results) {
        askForBattery();
    }

    private void askForBattery() {
        startActivity(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + getPackageName())));
    }

    /** A color of the phone's own palette, which follows the wallpaper since Android 12. */
    private int color(String name, int before12) {
        int id = Build.VERSION.SDK_INT >= 31 ? getResources().getIdentifier(name, "color", "android") : 0;
        return id == 0 ? before12 : getColor(id);
    }

    private String colors(boolean dark) {
        if (Build.VERSION.SDK_INT < 31) return "";
        StringBuilder script = new StringBuilder();
        for (String[] c : new String[][] { // name in style.css, light, dark
            {"bg", "neutral1_50", "neutral1_900"}, {"side", "neutral2_100", "neutral2_800"}, {"card", "neutral1_10", "neutral1_800"},
            {"raised", "neutral2_100", "neutral2_700"}, {"line", "neutral2_200", "neutral2_700"}, {"ink", "neutral1_900", "neutral1_50"},
            {"muted", "neutral2_700", "neutral2_200"}, {"control", "neutral2_500", "neutral2_400"},
            {"accent", "accent1_600", "accent1_200"}, {"on-accent", "accent1_0", "accent1_800"},
        }) {
            script.append(String.format("document.documentElement.style.setProperty('--%s', '#%06x');", c[0],
                color("system_" + c[dark ? 2 : 1], 0) & 0xffffff));
        }
        return script.toString();
    }

    private class App {
        /** Closes the Tailscale page, which lies on top of this activity. */
        @JavascriptInterface
        public void back() {
            if (atTailscale) startActivity(new Intent(MainActivity.this, MainActivity.class).putExtra("back", true)
                .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP));
        }

        @JavascriptInterface
        public boolean mayRun() {
            return getSystemService(PowerManager.class).isIgnoringBatteryOptimizations(getPackageName());
        }

        @JavascriptInterface
        public void askToRun() {
            runOnUiThread(() -> {
                if (Build.VERSION.SDK_INT >= 33) requestPermissions(new String[] {Manifest.permission.POST_NOTIFICATIONS}, 0);
                else askForBattery();
            });
        }

        /** The installed WhatsApp apps, separated by spaces. The names are in the manifest too. */
        @JavascriptInterface
        public String whatsApps() {
            StringBuilder installed = new StringBuilder();
            for (String name : new String[] {"com.whatsapp.w4b", "com.whatsapp"})
                if (getPackageManager().getLaunchIntentForPackage(name) != null) installed.append(name).append(' ');
            return installed.toString();
        }

        @JavascriptInterface
        public void openWhatsApp(String name) {
            startActivity(getPackageManager().getLaunchIntentForPackage(name));
        }

        @JavascriptInterface
        public void copy(String text) {
            getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("ChatConnector", text));
        }
    }
}
