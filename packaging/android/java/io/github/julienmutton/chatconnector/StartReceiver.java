package io.github.julienmutton.chatconnector;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import java.io.File;

/** Starts the server after the phone starts or the app is updated, if the owner switched that on (see autostart_android.go). */
public class StartReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        if (new File(context.getFilesDir(), ".config/ChatConnector/autostart").exists())
            context.startForegroundService(new Intent(context, ServerService.class));
    }
}
