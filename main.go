package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

var scopes = []string{drive.DriveScope}

// ======== AUTH FUNCTIONS ==========
func getClient(config *oauth2.Config) *http.Client {
	tokFile := "token.json"
	tok, err := tokenFromFile(tokFile)
	if err != nil {
		tok = getTokenFromWeb(config)
		saveToken(tokFile, tok)
	}
	return config.Client(context.Background(), tok)
}

func tokenFromFile(file string) (*oauth2.Token, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := &oauth2.Token{}
	err = json.NewDecoder(f).Decode(tok)
	return tok, err
}

func getTokenFromWeb(config *oauth2.Config) *oauth2.Token {
	authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
	fmt.Printf("Go to the following link in your browser then type the authorization code: \n%v\n", authURL)

	var authCode string
	if _, err := fmt.Scan(&authCode); err != nil {
		log.Fatalf("Unable to read authorization code: %v", err)
	}

	tok, err := config.Exchange(context.TODO(), authCode)
	if err != nil {
		log.Fatalf("Unable to retrieve token from web: %v", err)
	}
	return tok
}

func saveToken(path string, token *oauth2.Token) {
	fmt.Printf("Saving credential file to: %s\n", path)
	f, err := os.Create(path)
	if err != nil {
		log.Fatalf("Unable to save oauth token: %v", err)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(token)
}

// ======== BACKUP LOGIC ==========
func createFolder(srv *drive.Service, name string, parentID string) string {
	folder := &drive.File{
		Name:     name,
		MimeType: "application/vnd.google-apps.folder",
	}
	if parentID != "" {
		folder.Parents = []string{parentID}
	}
	newFolder, err := srv.Files.Create(folder).Do()
	if err != nil {
		log.Fatalf("Unable to create folder: %v", err)
	}
	return newFolder.Id
}

func backupFolder(srv *drive.Service, srcFolderID, destFolderID string) {
	pageToken := ""
	totalFiles := 0

	for {
		query := fmt.Sprintf("'%s' in parents and trashed=false", srcFolderID)
		req := srv.Files.List().Q(query).Fields("nextPageToken, files(id, name, mimeType)").PageSize(10)
		if pageToken != "" {
			req = req.PageToken(pageToken)
		}

		r, err := req.Do()
		if err != nil {
			log.Fatalf("Unable to list files: %v", err)
		}

		totalFiles += len(r.Files)
		fmt.Printf("Folder %s contains %d items (this page)\n", srcFolderID, len(r.Files))

		for _, item := range r.Files {
			if item.MimeType == "application/vnd.google-apps.folder" {
				fmt.Printf("[Folder] %s\n", item.Name)
				newSubFolderID := createFolder(srv, item.Name, destFolderID)
				backupFolder(srv, item.Id, newSubFolderID)
			} else {
				fmt.Printf("  Copying file: %s\n", item.Name)
				_, err := srv.Files.Copy(item.Id, &drive.File{Parents: []string{destFolderID}, Name: item.Name}).Do()
				if err != nil {
					log.Printf("Failed to copy %s: %v", item.Name, err)
				}
			}
		}

		pageToken = r.NextPageToken
		if pageToken == "" {
			break
		}
	}

	fmt.Printf("Backup complete for folder %s. Total files processed: %d\n", srcFolderID, totalFiles)
}

// ======== MAIN ==========
func main() {
	// Embed your folder URL here
	folderURL := ""
	srcFolderID := strings.TrimPrefix(folderURL, "https://drive.google.com/drive/folders/")

	ctx := context.Background()
	b, err := os.ReadFile("credentials.json")
	if err != nil {
		log.Fatalf("Unable to read credentials.json: %v", err)
	}

	config, err := google.ConfigFromJSON(b, scopes...)
	if err != nil {
		log.Fatalf("Unable to parse credentials.json: %v", err)
	}

	client := getClient(config)
	srv, err := drive.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		log.Fatalf("Unable to create Drive client: %v", err)
	}

	// Create backup folder in Drive
	backupFolderName := "Backup - " + srcFolderID
	destFolderID := createFolder(srv, backupFolderName, "")

	// Start backup
	backupFolder(srv, srcFolderID, destFolderID)
}
