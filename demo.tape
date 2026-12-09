# /home/archusr/Development/cmd-launcher/demo.tape
Output demo.gif

Set Shell "bash"
Set FontSize 16
Set Width 850
Set Height 780
Set Padding 20
Set Theme "Catppuccin Mocha"
Set TypingSpeed 55ms

# Off-camera setup: move into project dir, back up app.db, compile, and launch
Hide
Type "cd /home/archusr/Development/cmd-launcher"
Enter
Type "[ -f app.db ] && cp app.db app.db.vhs.bak"
Enter
Type "go build -o ./cmd-launcher-demo ."
Enter
Sleep 1.5s
Type "./cmd-launcher-demo"
Enter
Sleep 600ms
Show

# 1. Add a new command via the bottom form
# (If app.db is empty, focus starts in Name; if populated, Tab moves into Name)
Sleep 800ms
Tab
Sleep 300ms
Type "Disk Usage"
Sleep 250ms
Tab
Sleep 250ms
Type "Show human-readable filesystem usage"
Sleep 250ms
Tab
Sleep 250ms
Type "df -h"
Sleep 500ms
Enter
Sleep 1.2s

# 2. Add a second command so list navigation and search are clear
Tab
Sleep 300ms
Type "Docker PS"
Sleep 250ms
Tab
Sleep 250ms
Type "List running containers"
Sleep 250ms
Tab
Sleep 250ms
Type "docker ps --format 'table {{.Names}}\t{{.Status}}'"
Sleep 500ms
Enter
Sleep 1.2s

# 3. Navigate the command list
Down
Sleep 600ms
Up
Sleep 600ms

# 4. Filter commands using '/' search
Type "/"
Sleep 400ms
Type "disk"
Sleep 1s
Enter
Sleep 700ms

# 5. Edit the selected command ('e')
Type "e"
Sleep 600ms
Tab
Sleep 300ms
Ctrl+U
Type "Check mounted drive space"
Sleep 500ms
Enter
Sleep 1.2s

# Clear the search filter ('esc')
Escape
Sleep 800ms

# 6. Delete a command ('d') with confirmation
Down
Sleep 500ms
Type "d"
Sleep 800ms
Left
Sleep 600ms
Enter
Sleep 1.2s

# 7. Quit cleanly and restore original state off-camera
Type "q"
Sleep 400ms

Hide
Type "rm -f ./cmd-launcher-demo app.db"
Enter
Type "[ -f app.db.vhs.bak ] && mv app.db.vhs.bak app.db"
Enter
Show
