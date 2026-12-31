package io.github.julienmutton.chatconnector;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.Uri;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;
import android.util.Log;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;

/** Keeps the ChatConnector program running. The permanent notification is what stops Android from ending it. */
public class ServerService extends Service {
    private Process server;
    private PowerManager.WakeLock awake;

    static ProcessBuilder program(Context context, String... command) {
        ProcessBuilder builder = new ProcessBuilder(command);
        builder.environment().put("HOME", context.getFilesDir().getPath());
        builder.environment().put("TMPDIR", context.getCacheDir().getPath());
        return builder;
    }

    static String path(Context context) {
        return context.getApplicationInfo().nativeLibraryDir + "/libchatconnector.so";
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        NotificationManager manager = getSystemService(NotificationManager.class);
        manager.createNotificationChannel(new NotificationChannel("server", getString(R.string.server), NotificationManager.IMPORTANCE_LOW));
        manager.createNotificationChannel(new NotificationChannel("alerts", getString(R.string.problems), NotificationManager.IMPORTANCE_HIGH));
        Notification notification = notification("server").setContentTitle(getString(R.string.running)).build();
        if (Build.VERSION.SDK_INT >= 34) startForeground(1, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
        else startForeground(1, notification);
        if (awake == null) {
            // Without it the phone sleeps with the screen off and AI apps get no answer.
            awake = getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "chatconnector:server");
            awake.acquire();
            new Thread(this::run).start();
        }
        return START_STICKY;
    }

    private Notification.Builder notification(String channel) {
        return new Notification.Builder(this, channel)
            .setSmallIcon(R.drawable.status)
            .setContentIntent(PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), PendingIntent.FLAG_IMMUTABLE));
    }

    /** Shows what the program reports in lines of the form NOTIFY page text. The page is what a tap opens; empty means this app. Its other output is in its log file already. */
    private void follow(InputStream output) throws IOException {
        BufferedReader lines = new BufferedReader(new InputStreamReader(output, StandardCharsets.UTF_8));
        for (String line; (line = lines.readLine()) != null; ) {
            if (!line.startsWith("NOTIFY ")) continue;
            String[] part = line.split(" ", 3);
            String page = part[1], text = part[2];
            Notification.Builder alert = notification("alerts");
            if (!page.isEmpty()) alert.setContentIntent(PendingIntent.getActivity(this, 1,
                new Intent(Intent.ACTION_VIEW, Uri.parse(page)), PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT));
            // A waiting message does not replace a problem that is still shown.
            getSystemService(NotificationManager.class).notify(page.isEmpty() ? 2 : 3, alert.setContentTitle("ChatConnector")
                .setContentText(text).setStyle(new Notification.BigTextStyle().bigText(text)).setAutoCancel(true).build());
        }
    }

    private void run() {
        try {
            // Android can end this app without ending the program it had started.
            program(this, "pkill", "-f", path(this)).start().waitFor();
            synchronized (this) {
                server = program(this, path(this), "--background").redirectErrorStream(true).start();
            }
            follow(server.getInputStream());
            Log.i("ChatConnector", "server ended with " + server.waitFor());
        } catch (IOException | InterruptedException e) {
            Log.e("ChatConnector", "server not started", e);
        }
        stopSelf(); // the program restarts itself after a crash, so it only ends when the owner quits
    }

    @Override
    public void onDestroy() {
        synchronized (this) {
            if (server != null) server.destroy();
        }
        awake.release();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
