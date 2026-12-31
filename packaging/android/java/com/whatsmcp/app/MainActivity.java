package com.whatsmcp.app;

import android.Manifest;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.PowerManager;
import android.provider.Settings;
import android.util.Log;
import android.webkit.JavascriptInterface;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;

/** Shows the same window as the desktop app. */
public class MainActivity extends Activity {
    private WebView window;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        window = new WebView(this);
        window.getSettings().setJavaScriptEnabled(true);
        window.getSettings().setJavaScriptCanOpenWindowsAutomatically(true); // to open the passkey page in the browser
        window.addJavascriptInterface(new Clipboard(), "androidClipboard");
        window.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if ("127.0.0.1".equals(request.getUrl().getHost())) return false;
                try {
                    startActivity(new Intent(Intent.ACTION_VIEW, request.getUrl()));
                } catch (ActivityNotFoundException e) {
                    Toast.makeText(MainActivity.this, "No browser is installed", Toast.LENGTH_LONG).show();
                }
                return true;
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                // Android's web view refuses the page's own copy function.
                view.evaluateJavascript("navigator.clipboard.writeText = async text => androidClipboard.copy(text)", null);
            }
        });
        setContentView(window);
        if (Build.VERSION.SDK_INT >= 33) requestPermissions(new String[] {Manifest.permission.POST_NOTIFICATIONS}, 0);
        if (!getSystemService(PowerManager.class).isIgnoringBatteryOptimizations(getPackageName()))
            startActivity(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + getPackageName())));
        open(getIntent());
    }

    @Override
    protected void onNewIntent(Intent intent) {
        open(intent);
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
                Log.e("whatsMCP", "window not opened", e);
            }
        }).start();
    }

    @Override
    public void onBackPressed() {
        if (window.canGoBack()) window.goBack();
        else super.onBackPressed();
    }

    private class Clipboard {
        @JavascriptInterface
        public void copy(String text) {
            getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("whatsMCP", text));
        }
    }
}
