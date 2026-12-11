# Started working on cli dirread

Mkfifo is showing error, maybe mkfifo doesn't exist, or doesn't work on windows.

i checked pipe doesn't work the same way as linux, slightly different.

For now, i want faster deployment so shfting to sockets. as they are similar in each os.

Tested sockets successfully.

communication can work, but installations differ from each other and since i'll be using package managers, first i'll work with cli only.

Reading Directories from cli.

removed goroutines as it works with command and doesn't need to exist in the background.

added middle click to go back

now we can go forward and backward in sections.
left click: copy path
middle click: back (folder)
right click: go inside folder

However the boundaries of layout is set when it is launched, so it doesn't change with increased content.

cleaned directory,

